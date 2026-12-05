package outbound

import (
	"time"

	"aman/internal/domains/app"
	"aman/internal/domains/otp"
	"aman/internal/domains/ott"
	"aman/internal/domains/session"
)

// AppRepository is the outbound port for app persistence.
type AppRepository interface {
	Create(a app.App) (app.App, error)
	FindByID(id string) (*app.App, error)
	FindAll() ([]app.App, error)
	FindPage(search string, createdFrom, createdUntil *time.Time, limit, offset int) ([]app.App, int64, error)
	Update(a app.App) (app.App, error)
	Delete(id string) error
}

// SessionQuery is the persistence-level filter for admin session tables.
type SessionQuery struct {
	AppID        string
	Search       string
	Status       string
	CreatedFrom  *time.Time
	CreatedUntil *time.Time
	Limit        int
	Offset       int
}

// SessionStats is the aggregate used by the dashboard.
type SessionStats struct {
	Total    int64
	Active   int64
	Pending  int64
	Expired  int64
	Revoked  int64
	Infinite int64
	Today    int64
	Unique   int64
}

// DailyCount is one point on the dashboard chart.
type DailyCount struct {
	Day   time.Time
	Count int64
}

// AppCount is the number of sessions belonging to one app.
type AppCount struct {
	AppID string
	Count int64
}

// HourlyCount is the number of sessions created in one hour of the day.
type HourlyCount struct {
	Hour  int
	Count int64
}

// OTPFailureStat is one identifier's failed OTP attempts.
type OTPFailureStat struct {
	AppID      string
	Identifier string
	Count      int64
	LastAt     time.Time
	IP         string
}

// OTPFailureSummary is the dashboard aggregate for wrong OTP codes.
type OTPFailureSummary struct {
	Total  int64
	Unique int64
	Rows   []OTPFailureStat
}

// SessionRepository is the outbound port for session persistence.
type SessionRepository interface {
	Create(s session.Session) (session.Session, error)
	FindByID(id string) (*session.Session, error)
	FindByToken(token string) (*session.Session, error)
	FindAll() ([]session.Session, error)
	FindPage(q SessionQuery) ([]session.Session, int64, error)
	FindActiveByAppAndIdentifier(appID, identifier string) ([]session.Session, error)
	LatestCreatedAt(appID, identifier string) (*time.Time, error)
	Stats(appID, status string, now time.Time, since, until *time.Time) (SessionStats, error)
	DailyCounts(appID, status string, since time.Time, until *time.Time) ([]DailyCount, error)
	AppCounts(appID, status string, since, until *time.Time) ([]AppCount, error)
	HourlyCounts(appID, status string, since, until *time.Time) ([]HourlyCount, error)
	MarkActive(id string) error
	Revoke(id string) error
	RevokeMany(ids []string) error
	RevokeAll(appID, identifier string) error
	DeleteExpired(before time.Time) error
}

// OTPRepository is the outbound port for OTP persistence.
type OTPRepository interface {
	Create(o otp.Otp) (otp.Otp, error)
	// FindActive returns the most recent matching unused challenge that has not expired.
	FindActive(appID, identifier, channel string) (*otp.Otp, error)
	// Consume verifies and consumes an unused, unexpired challenge.
	// It returns otp.ErrWrongCode when the challenge exists and the code differs.
	Consume(appID, identifier, code, hash string) (otp.Otp, error)
	// RecordFailure stores one failed verification for abuse tracking.
	RecordFailure(a otp.Attempt) error
	// FailureStats aggregates failed verifications for the dashboard.
	FailureStats(appID string, since, until *time.Time, limit int) (OTPFailureSummary, error)
}

// OTTRepository is the outbound port for one-time ticket persistence.
type OTTRepository interface {
	Create(o ott.OTT) (ott.OTT, error)
	FindByToken(token string) (*ott.OTT, error)
	MarkUsed(id string) error
	DeleteExpired(before time.Time) error
}
