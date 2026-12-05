package services

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"aman/internal/domains/app"
	"aman/internal/domains/event"
	"aman/internal/domains/otp"
	"aman/internal/domains/ott"
	"aman/internal/domains/session"
	"aman/internal/ports/inbound"
	"aman/internal/ports/outbound"
)

// AuthService owns the CAS authentication flow: send OTP, verify OTP, check
// an existing CAS session, exchange an OTT for credentials and log out.
type AuthService struct {
	apps      outbound.AppRepository
	sessions  outbound.SessionRepository
	otps      outbound.OTPRepository
	otts      outbound.OTTRepository
	hasher    outbound.AuthHash
	jwt       outbound.JWTService
	generator outbound.OTPGenerator
	notifier  outbound.Notifier
	cipher    outbound.SecretCipher
	webhooks  *WebhookService
	geoIP     outbound.GeoIPResolver
}

func NewAuthService(
	apps outbound.AppRepository,
	sessions outbound.SessionRepository,
	otps outbound.OTPRepository,
	otts outbound.OTTRepository,
	hasher outbound.AuthHash,
	jwt outbound.JWTService,
	generator outbound.OTPGenerator,
	notifier outbound.Notifier,
	cipher outbound.SecretCipher,
	webhooks *WebhookService,
	geoIP outbound.GeoIPResolver,
) *AuthService {
	return &AuthService{
		apps:      apps,
		sessions:  sessions,
		otps:      otps,
		otts:      otts,
		hasher:    hasher,
		jwt:       jwt,
		generator: generator,
		notifier:  notifier,
		cipher:    cipher,
		webhooks:  webhooks,
		geoIP:     geoIP,
	}
}

// SendOTP creates an OTP for the given identifier and delivers it through the
// channel configured on the app (sms, email or both).
func (s *AuthService) SendOTP(ctx context.Context, cmd inbound.SendOTPCommand) (*inbound.OTPChallenge, error) {
	a, err := s.apps.FindByID(cmd.AppID)
	if err != nil {
		return nil, err
	}
	appEntity := a.Normalize()
	if _, err := s.authLocation(appEntity, cmd.IP, cmd.Country, cmd.City, cmd.Region, false); err != nil {
		return nil, err
	}

	identifier := strings.TrimSpace(cmd.Identifier)
	channel, err := resolveChannel(appEntity, identifier)
	if err != nil {
		return nil, err
	}

	if active, findErr := s.otps.FindActive(appEntity.ID.String(), identifier, channel); findErr == nil {
		if active.Hash != nil && active.ExpireAt != nil && active.ExpireAt.After(time.Now()) {
			return &inbound.OTPChallenge{
				AppID: appEntity.ID.String(), Identifier: identifier, Channel: channel,
				OTPHash: *active.Hash, Length: appEntity.OTPLength, ExpiresAt: *active.ExpireAt,
			}, nil
		}
	} else if !errors.Is(findErr, otp.ErrNotFound) {
		return nil, findErr
	}

	code, err := s.generator.GenerateOTP(appEntity.OTPLength, appEntity.OTPCharset)
	if err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(appEntity.OTPExpire)
	hash := s.hasher.CreateAuthHash(appEntity, identifier, cmd.UserAgent, expiresAt)
	if hash == "" {
		return nil, fmt.Errorf("APP_SECRET is not configured")
	}

	if _, err := s.otps.Create(otp.Otp{
		AppID:      appEntity.ID,
		Identifier: identifier,
		Type:       channel,
		Code:       code,
		Hash:       &hash,
		ExpireAt:   &expiresAt,
	}); err != nil {
		return nil, err
	}

	if err := s.deliver(appEntity, channel, identifier, code); err != nil {
		return nil, err
	}

	s.webhooks.Emit(ctx, &appEntity, event.OTPSent, map[string]any{
		"identifier": identifier,
		"channel":    channel,
		"expires_at": expiresAt,
	})

	return &inbound.OTPChallenge{
		AppID:      appEntity.ID.String(),
		Identifier: identifier,
		Channel:    channel,
		OTPHash:    hash,
		Length:     appEntity.OTPLength,
		ExpiresAt:  expiresAt,
	}, nil
}

// VerifyOTP consumes a valid OTP, creates a CAS session and issues an OTT.
// Custom apps can use the session immediately. Managed sessions activate
// when their app exchanges the OTT.
func (s *AuthService) VerifyOTP(ctx context.Context, cmd inbound.VerifyOTPCommand) (*inbound.AuthResult, error) {
	a, err := s.apps.FindByID(cmd.AppID)
	if err != nil {
		return nil, err
	}
	appEntity := a.Normalize()
	location, err := s.authLocation(appEntity, cmd.IP, cmd.Country, cmd.City, cmd.Region, true)
	if err != nil {
		return nil, err
	}

	if !s.hasher.VerifyAuthHash(cmd.OTPHash, appEntity, strings.TrimSpace(cmd.Identifier), cmd.UserAgent) {
		return nil, fmt.Errorf("%w: cannot verify otp hash", otp.ErrInvalid)
	}

	consumed, err := s.otps.Consume(appEntity.ID.String(), strings.TrimSpace(cmd.Identifier), cmd.Code, cmd.OTPHash)
	if err != nil {
		if errors.Is(err, otp.ErrWrongCode) {
			s.recordFailure(appEntity, cmd, location)
		}
		return nil, err
	}

	identifier := consumed.Identifier
	mobile, email := splitIdentifier(identifier)
	now := time.Now()
	ttl := appEntity.SessionTTL()

	token, err := s.jwt.CreateToken(appEntity.ID.String(), identifier, ttl)
	if err != nil {
		return nil, err
	}

	// LastLoginAt is the creation time of the most recent session that already
	// existed before this one. It is not "now": the current login is the row
	// being inserted and its CreatedAt already carries that information.
	var lastLoginAt *time.Time
	if latest, err := s.sessions.LatestCreatedAt(appEntity.ID.String(), identifier); err == nil {
		lastLoginAt = latest
	}

	status := session.StatusPending
	if appEntity.CustomAuthEnabled {
		status = session.StatusActive
	}
	created, err := s.sessions.Create(session.Session{
		AppID:       appEntity.ID,
		Token:       token,
		Identifier:  identifier,
		Mobile:      mobile,
		Email:       email,
		UserAgent:   cmd.UserAgent,
		IP:          cmd.IP,
		Country:     location.Country,
		City:        location.City,
		Region:      location.Region,
		Device:      cmd.Device,
		Status:      status,
		IsLoggedIn:  appEntity.CustomAuthEnabled,
		Infinite:    appEntity.InfiniteSession,
		LastLoginAt: lastLoginAt,
		ExpiresAt:   now.Add(ttl),
	})
	if err != nil {
		return nil, err
	}

	ottToken, err := s.issueOTT(&appEntity, &created)
	if err != nil {
		return nil, err
	}

	s.webhooks.Emit(ctx, &appEntity, event.SessionCreated, map[string]any{
		"session_id": created.ID.String(),
		"identifier": identifier,
		"status":     created.Status,
		"expires_at": created.ExpiresAt,
		"infinite":   created.Infinite,
	})

	return &inbound.AuthResult{
		App:         &appEntity,
		Session:     &created,
		OTT:         ottToken,
		RedirectURL: redirectWithOTT(&appEntity, cmd.ReturnTo, ottToken),
	}, nil
}

func (s *AuthService) authLocation(a app.App, ip, country, city, region string, enrich bool) (outbound.IPLocation, error) {
	location := outbound.IPLocation{Country: country, City: city, Region: region}
	restricted := len(a.AllowedCountries) > 0
	needsLookup := restricted || (enrich && (country == "" || city == "" || region == ""))
	var resolved outbound.IPLocation
	var lookupErr error
	if needsLookup && s.geoIP != nil {
		resolved, lookupErr = s.geoIP.Lookup(ip)
	}

	if restricted {
		if lookupErr != nil || !a.AllowsCountry(resolved.Country) {
			return outbound.IPLocation{}, app.ErrCountryRestricted
		}
		// The allowlist must use server-resolved data, never a client-supplied
		// country header. Persist the same authoritative country on the session.
		location.Country = resolved.Country
	}

	if lookupErr == nil {
		if location.Country == "" {
			location.Country = resolved.Country
		}
		if location.City == "" {
			location.City = resolved.City
		}
		if location.Region == "" {
			location.Region = resolved.Region
		}
	}
	return location, nil
}

// Check reports whether the browser still has a valid CAS session. When it
// does, a fresh OTT is issued for the callback redirect.
func (s *AuthService) Check(ctx context.Context, cmd inbound.CheckCommand) (*inbound.CheckResult, error) {
	if strings.TrimSpace(cmd.SessionToken) == "" {
		return &inbound.CheckResult{}, nil
	}

	sess, err := s.sessions.FindByToken(cmd.SessionToken)
	if err != nil || sess.AppID.String() != cmd.AppID || !sess.Active(time.Now()) || !sess.MatchesAgent(cmd.UserAgent) {
		return &inbound.CheckResult{}, nil
	}

	a, err := s.apps.FindByID(cmd.AppID)
	if err != nil {
		return nil, err
	}
	appEntity := a.Normalize()

	ottToken, err := s.issueOTT(&appEntity, sess)
	if err != nil {
		return nil, err
	}

	s.webhooks.Emit(ctx, &appEntity, event.OTTIssued, map[string]any{
		"session_id": sess.ID.String(),
		"identifier": sess.Identifier,
	})

	return &inbound.CheckResult{
		Authenticated: true,
		OTT:           ottToken,
		RedirectURL:   redirectWithOTT(&appEntity, cmd.ReturnTo, ottToken),
	}, nil
}

// VerifyOTT exchanges a one-time ticket for the session credentials and marks
// the pending session as active.
func (s *AuthService) VerifyOTT(ctx context.Context, cmd inbound.VerifyOTTCommand) (*inbound.Credentials, error) {
	ticket, err := s.otts.FindByToken(strings.TrimSpace(cmd.OTT))
	if err != nil {
		return nil, err
	}
	if ticket.AppID.String() != cmd.AppID {
		return nil, ott.ErrForbidden
	}
	if ticket.Used {
		return nil, ott.ErrUsed
	}
	if !ticket.ExpireAt.After(time.Now()) {
		return nil, ott.ErrExpired
	}

	sess, err := s.sessions.FindByID(ticket.SessionID.String())
	if err != nil {
		return nil, err
	}
	if sess.AppID.String() != cmd.AppID {
		return nil, session.ErrForbidden
	}
	if !sess.MatchesAgent(cmd.UserAgent) {
		return nil, session.ErrForbidden
	}
	now := time.Now()
	if !sess.ExpiresAt.After(now) || (!sess.Pending() && !sess.Active(now)) {
		return nil, session.ErrExpired
	}

	if err := s.otts.MarkUsed(ticket.ID.String()); err != nil {
		return nil, err
	}
	if sess.Pending() {
		if err := s.sessions.MarkActive(sess.ID.String()); err != nil {
			return nil, err
		}
	}

	a, err := s.apps.FindByID(cmd.AppID)
	if err != nil {
		return nil, err
	}
	appEntity := a.Normalize()

	s.webhooks.Emit(ctx, &appEntity, event.OTTVerified, map[string]any{
		"session_id": sess.ID.String(),
		"identifier": sess.Identifier,
	})

	return &inbound.Credentials{
		AppID:        appEntity.ID.String(),
		SessionID:    sess.ID.String(),
		SessionToken: sess.Token,
		Identifier:   sess.Identifier,
		Mobile:       sess.Mobile,
		Email:        sess.Email,
		ExpiresAt:    sess.ExpiresAt,
		Infinite:     sess.Infinite,
	}, nil
}

// Logout revokes the current CAS session.
func (s *AuthService) Logout(ctx context.Context, cmd inbound.LogoutCommand) error {
	if strings.TrimSpace(cmd.SessionToken) == "" {
		return nil
	}

	sess, err := s.sessions.FindByToken(cmd.SessionToken)
	if err != nil {
		return nil
	}
	if err := s.sessions.Revoke(sess.ID.String()); err != nil {
		return err
	}

	if a, err := s.apps.FindByID(sess.AppID.String()); err == nil {
		appEntity := a.Normalize()
		s.webhooks.Emit(ctx, &appEntity, event.LoggedOut, map[string]any{
			"session_id": sess.ID.String(),
			"identifier": sess.Identifier,
		})
	}
	return nil
}

// OTPFailures aggregates failed OTP verifications for the admin dashboard.
func (s *AuthService) OTPFailures(_ context.Context, appID string, since, until *time.Time, limit int) (inbound.OTPFailureSummary, error) {
	summary, err := s.otps.FailureStats(appID, since, until, limit)
	if err != nil {
		return inbound.OTPFailureSummary{}, err
	}
	rows := make([]inbound.OTPFailureStat, len(summary.Rows))
	for i, row := range summary.Rows {
		rows[i] = inbound.OTPFailureStat{
			AppID:      row.AppID,
			Identifier: row.Identifier,
			Count:      row.Count,
			LastAt:     row.LastAt,
			IP:         row.IP,
		}
	}
	return inbound.OTPFailureSummary{Total: summary.Total, Unique: summary.Unique, Rows: rows}, nil
}

// recordFailure stores a wrong-code attempt for abuse tracking. It is best
// effort: a tracking failure must never change the authentication result.
func (s *AuthService) recordFailure(a app.App, cmd inbound.VerifyOTPCommand, location outbound.IPLocation) {
	_ = s.otps.RecordFailure(otp.Attempt{
		AppID:      a.ID,
		Identifier: strings.TrimSpace(cmd.Identifier),
		IP:         cmd.IP,
		Country:    location.Country,
		City:       location.City,
		Region:     location.Region,
		Device:     cmd.Device,
		UserAgent:  cmd.UserAgent,
	})
}

func (s *AuthService) issueOTT(a *app.App, sess *session.Session) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}

	if _, err := s.otts.Create(ott.OTT{
		AppID:      a.ID,
		SessionID:  sess.ID,
		Token:      token,
		Identifier: sess.Identifier,
		ExpireAt:   time.Now().Add(a.OTTExpire),
	}); err != nil {
		return "", err
	}
	return token, nil
}

func (s *AuthService) deliver(a app.App, channel, identifier, code string) error {
	message := strings.ReplaceAll(a.OTPMessageTemplate, "{{otp}}", code)
	switch channel {
	case app.OTPChannelEmail:
		provider, err := s.notificationProvider(a.EmailBaseURL, a.EmailAPIKey)
		if err != nil {
			return err
		}
		return s.notifier.SendEmail(provider, identifier, a.Name, message)
	default:
		provider, err := s.notificationProvider(a.SMSBaseURL, a.SMSAPIKey)
		if err != nil {
			return err
		}
		return s.notifier.SendSMS(provider, identifier, message)
	}
}

func (s *AuthService) notificationProvider(baseURL, encryptedKey string) (outbound.NotificationProvider, error) {
	provider := outbound.NotificationProvider{BaseURL: baseURL}
	if encryptedKey == "" {
		return provider, nil
	}
	key, err := s.cipher.Decrypt(encryptedKey)
	if err != nil {
		return provider, fmt.Errorf("decrypt notification api key: %w", err)
	}
	provider.APIKey = key
	return provider, nil
}

// redirectWithOTT appends the ticket to the app callback, or to the URL the
// user originally visited when the app allows it and the origin matches.
func redirectWithOTT(a *app.App, returnTo, ottToken string) string {
	target := a.CallbackURL
	if a.RedirectBack && sameOrigin(a.Url, returnTo) {
		target = returnTo
	}
	return appendQuery(target, "ott", ottToken)
}

func sameOrigin(appURL, target string) bool {
	appURL = strings.TrimSpace(appURL)
	target = strings.TrimSpace(target)
	if appURL == "" || target == "" {
		return false
	}

	a, err := url.Parse(appURL)
	if err != nil || a.Scheme == "" || a.Host == "" {
		return false
	}
	t, err := url.Parse(target)
	if err != nil || t.Scheme == "" || t.Host == "" {
		return false
	}
	return strings.EqualFold(a.Scheme, t.Scheme) && strings.EqualFold(a.Host, t.Host)
}
