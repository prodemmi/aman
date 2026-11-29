package otp

import (
	"time"

	"github.com/google/uuid"
)

// Attempt is one failed OTP verification. Only the request context is kept:
// storing the submitted code would turn an audit trail into a credential leak.
type Attempt struct {
	ID         uuid.UUID
	AppID      uuid.UUID
	Identifier string
	IP         string
	Country    string
	City       string
	Region     string
	Device     string
	UserAgent  string

	CreatedAt time.Time
}
