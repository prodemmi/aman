package models

import "github.com/google/uuid"

// OTPAttempt is a failed OTP verification, kept for dashboard abuse tracking.
type OTPAttempt struct {
	BaseModel

	AppID      uuid.UUID `gorm:"index" json:"app_id"`
	Identifier string    `gorm:"index" json:"identifier"`
	IP         string    `json:"ip"`
	Country    string    `json:"country"`
	City       string    `json:"city"`
	Region     string    `json:"region"`
	Device     string    `json:"device"`
	UserAgent  string    `json:"user_agent"`
}

func (OTPAttempt) TableName() string { return "otp_attempts" }
