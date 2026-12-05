package services

import (
	"context"
	"testing"
	"time"

	"aman/internal/adapters/outbound/notification"
	"aman/internal/adapters/outbound/otpgen"
	"aman/internal/adapters/outbound/postgres"
	"aman/internal/adapters/outbound/security"
	"aman/internal/adapters/outbound/webhook"
	"aman/internal/domains/app"
	"aman/internal/domains/otp"
	"aman/internal/domains/ott"
	"aman/internal/domains/session"
	"aman/internal/ports/inbound"
	"aman/internal/ports/outbound"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestOTPToOTTCredentialsFlow(t *testing.T) {
	t.Run("managed session activates on ticket exchange", func(t *testing.T) {
		testOTPToOTTCredentialsFlow(t, false)
	})
	t.Run("custom session activates on code verification", func(t *testing.T) {
		testOTPToOTTCredentialsFlow(t, true)
	})
}

func testOTPToOTTCredentialsFlow(t *testing.T, customAuth bool) {
	t.Helper()
	appID := uuid.New()
	sessionID := uuid.New()
	userAgent := "test-agent"
	identifier := "user@example.com"

	appEntity := app.App{
		ID:                appID,
		Name:              "Test",
		Url:               "https://app.example.com",
		CallbackURL:       "https://app.example.com/auth/callback",
		OTPChannel:        app.OTPChannelEmail,
		OTPExpire:         time.Minute,
		OTTExpire:         30 * time.Second,
		SessionTimeout:    time.Hour,
		CustomAuthEnabled: customAuth,
		AllowedCountries:  []string{"CA"},
	}

	var issued ott.OTT
	var createdSession session.Session
	var failures []otp.Attempt
	apps := &postgres.MockAppRepository{
		FindByIDFn: func(id string) (*app.App, error) {
			require.Equal(t, appID.String(), id)
			return &appEntity, nil
		},
	}

	sessions := &postgres.MockSessionRepository{
		CreateFn: func(s session.Session) (session.Session, error) {
			s.ID = sessionID
			createdSession = s
			return s, nil
		},
		FindByIDFn: func(id string) (*session.Session, error) {
			require.Equal(t, sessionID.String(), id)
			return &createdSession, nil
		},
		FindByTokenFn: func(token string) (*session.Session, error) {
			require.Equal(t, createdSession.Token, token)
			return &createdSession, nil
		},
		MarkActiveFn: func(id string) error {
			require.Equal(t, sessionID.String(), id)
			require.False(t, customAuth)
			createdSession.Status = session.StatusActive
			return nil
		},
	}

	otps := &postgres.MockOTPRepository{
		ConsumeFn: func(gotAppID, gotIdentifier, code, hash string) (otp.Otp, error) {
			require.Equal(t, appID.String(), gotAppID)
			require.Equal(t, identifier, gotIdentifier)
			require.NotEmpty(t, hash)
			if code != "12345" {
				return otp.Otp{}, otp.ErrWrongCode
			}
			return otp.Otp{AppID: appID, Identifier: identifier, Code: code}, nil
		},
		RecordFailureFn: func(attempt otp.Attempt) error {
			failures = append(failures, attempt)
			return nil
		},
	}

	otts := &postgres.MockOTTRepository{
		CreateFn: func(o ott.OTT) (ott.OTT, error) {
			o.ID = uuid.New()
			issued = o
			return o, nil
		},
		FindByTokenFn: func(token string) (*ott.OTT, error) {
			require.Equal(t, issued.Token, token)
			return &issued, nil
		},
	}

	notifier := &notification.MockNotifier{}
	sender := &webhook.MockSender{}

	svc := NewAuthService(
		apps,
		sessions,
		otps,
		otts,
		&security.MockAuthHash{},
		&security.MockJWTService{},
		&otpgen.MockGenerator{Code: "12345"},
		notifier,
		security.NewSecretCipher(),
		NewWebhookService(sender),
		staticGeoIP{location: outbound.IPLocation{Country: "CA", City: "Toronto", Region: "Ontario"}},
	)

	ctx := context.Background()

	challenge, err := svc.SendOTP(ctx, inbound.SendOTPCommand{
		AppID:      appID.String(),
		Identifier: identifier,
		UserAgent:  userAgent,
		IP:         "203.0.113.4",
	})
	require.NoError(t, err)
	require.Equal(t, app.OTPChannelEmail, challenge.Channel)
	require.Len(t, notifier.Emails, 1)

	verify := inbound.VerifyOTPCommand{
		AppID:      appID.String(),
		Identifier: identifier,
		Code:       "54321",
		OTPHash:    challenge.OTPHash,
		UserAgent:  userAgent,
		IP:         "203.0.113.4",
	}
	_, err = svc.VerifyOTP(ctx, verify)
	require.ErrorIs(t, err, otp.ErrWrongCode)
	require.Len(t, failures, 1)
	require.Equal(t, appID, failures[0].AppID)
	require.Equal(t, identifier, failures[0].Identifier)
	require.Equal(t, verify.IP, failures[0].IP)

	verify.Code = "12345"
	result, err := svc.VerifyOTP(ctx, verify)
	require.NoError(t, err)
	require.Len(t, failures, 1)
	require.Equal(t, "https://app.example.com/auth/callback?ott="+result.OTT, result.RedirectURL)
	require.Equal(t, "CA", createdSession.Country)
	require.Equal(t, "Toronto", createdSession.City)
	require.Equal(t, "Ontario", createdSession.Region)

	ticket := result.OTT
	check, err := svc.Check(ctx, inbound.CheckCommand{AppID: appID.String(), SessionToken: result.Session.Token, UserAgent: userAgent})
	require.NoError(t, err)
	require.Equal(t, customAuth, check.Authenticated)
	if customAuth {
		ticket = check.OTT
	}

	creds, err := svc.VerifyOTT(ctx, inbound.VerifyOTTCommand{
		AppID:     appID.String(),
		OTT:       ticket,
		UserAgent: userAgent,
	})
	require.NoError(t, err)
	require.Equal(t, identifier, creds.Identifier)
	require.Equal(t, sessionID.String(), creds.SessionID)
	require.Equal(t, appID.String()+":"+identifier, creds.SessionToken)
	require.True(t, createdSession.Active(time.Now()))
}

func TestSendOTPRejectsIdentifierForWrongChannel(t *testing.T) {
	appID := uuid.New()
	apps := &postgres.MockAppRepository{
		FindByIDFn: func(string) (*app.App, error) {
			return &app.App{ID: appID, OTPChannel: app.OTPChannelSMS}, nil
		},
	}

	svc := NewAuthService(
		apps,
		&postgres.MockSessionRepository{},
		&postgres.MockOTPRepository{},
		&postgres.MockOTTRepository{},
		&security.MockAuthHash{},
		&security.MockJWTService{},
		&otpgen.MockGenerator{},
		&notification.MockNotifier{},
		security.NewSecretCipher(),
		NewWebhookService(&webhook.MockSender{}),
		nil,
	)

	_, err := svc.SendOTP(context.Background(), inbound.SendOTPCommand{
		AppID:      appID.String(),
		Identifier: "user@example.com",
	})
	require.Error(t, err)
}

func TestSendOTPRejectsUnresolvedCountryForAllowlistedApp(t *testing.T) {
	appID := uuid.New()
	apps := &postgres.MockAppRepository{
		FindByIDFn: func(string) (*app.App, error) {
			return &app.App{ID: appID, AllowedCountries: []string{"CA"}}, nil
		},
	}
	notifier := &notification.MockNotifier{}
	svc := NewAuthService(
		apps,
		&postgres.MockSessionRepository{},
		&postgres.MockOTPRepository{},
		&postgres.MockOTTRepository{},
		&security.MockAuthHash{},
		&security.MockJWTService{},
		&otpgen.MockGenerator{Code: "12345"},
		notifier,
		security.NewSecretCipher(),
		NewWebhookService(&webhook.MockSender{}),
		nil,
	)

	_, err := svc.SendOTP(context.Background(), inbound.SendOTPCommand{
		AppID:      appID.String(),
		Identifier: "user@example.com",
		Country:    "CA", // Request headers are not authoritative for geo-fencing.
		IP:         "203.0.113.4",
	})
	require.ErrorIs(t, err, app.ErrCountryRestricted)
	require.Empty(t, notifier.Emails)
}

type staticGeoIP struct {
	location outbound.IPLocation
	err      error
}

func (s staticGeoIP) Lookup(string) (outbound.IPLocation, error) {
	return s.location, s.err
}
