package repos

import (
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	pgmodels "aman/internal/adapters/outbound/postgres/models"
	"aman/internal/domains/otp"
	"aman/internal/ports/outbound"
)

var _ outbound.OTPRepository = (*OTPRepository)(nil)

type OTPRepository struct {
	db *gorm.DB
}

func NewOTPRepository(db *gorm.DB) *OTPRepository {
	return &OTPRepository{db: db}
}

func (r *OTPRepository) Create(o otp.Otp) (otp.Otp, error) {
	m := pgmodels.ToModelOtp(o)
	if err := r.db.Create(&m).Error; err != nil {
		return otp.Otp{}, err
	}
	return pgmodels.ToDomainOtp(m), nil
}

func (r *OTPRepository) FindActive(appID, identifier, channel string) (*otp.Otp, error) {
	uid, err := uuid.Parse(appID)
	if err != nil {
		return nil, otp.ErrNotFound
	}
	var m pgmodels.Otp
	if err := r.db.
		Where("app_id = ? AND identifier = ? AND type = ? AND used = ?", uid, identifier, channel, false).
		Where("expire_at > ?", time.Now()).
		Order("created_at DESC").
		First(&m).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, otp.ErrNotFound
		}
		return nil, err
	}
	challenge := pgmodels.ToDomainOtp(m)
	return &challenge, nil
}

func (r *OTPRepository) RecordFailure(a otp.Attempt) error {
	m := pgmodels.ToModelOTPAttempt(a)
	return r.db.Create(&m).Error
}

func (r *OTPRepository) FailureStats(appID string, since, until *time.Time, limit int) (outbound.OTPFailureSummary, error) {
	where := "deleted_at IS NULL"
	args := make([]any, 0, 4)
	if appID != "" {
		where += " AND app_id = ?"
		args = append(args, appID)
	}
	if since != nil {
		where += " AND created_at >= ?"
		args = append(args, *since)
	}
	if until != nil {
		where += " AND created_at < ?"
		args = append(args, *until)
	}
	if limit < 1 {
		limit = 10
	}

	var summary outbound.OTPFailureSummary
	if err := r.db.Raw(`SELECT count(*), count(DISTINCT (app_id, identifier)) FROM otp_attempts WHERE `+where, args...).
		Row().Scan(&summary.Total, &summary.Unique); err != nil {
		return outbound.OTPFailureSummary{}, err
	}
	if err := r.db.Raw(`SELECT app_id::text AS app_id, identifier, count(*) AS count, max(created_at) AS last_at, (array_agg(ip ORDER BY created_at DESC, id DESC))[1] AS ip FROM otp_attempts WHERE `+where+` GROUP BY app_id, identifier ORDER BY count DESC, last_at DESC LIMIT ?`, append(args, limit)...).Scan(&summary.Rows).Error; err != nil {
		return outbound.OTPFailureSummary{}, err
	}
	return summary, nil
}

func (r *OTPRepository) Consume(appID, identifier, code, hash string) (otp.Otp, error) {
	uid, err := uuid.Parse(appID)
	if err != nil {
		return otp.Otp{}, otp.ErrInvalid
	}

	var m pgmodels.Otp
	result := r.db.
		Where("app_id = ?", uid).
		Where("identifier = ?", identifier).
		Where("used = ?", false).
		Where("hash = ?", hash).
		Where("expire_at > ?", time.Now()).
		First(&m)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return otp.Otp{}, otp.ErrNotFound
		}
		return otp.Otp{}, result.Error
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(m.Code)) != 1 {
		return otp.Otp{}, otp.ErrWrongCode
	}

	// Flip the flag conditionally so two concurrent verifications cannot both
	// consume the same code and create two sessions.
	now := time.Now()
	result = r.db.Model(&pgmodels.Otp{}).
		Where("id = ? AND used = ? AND expire_at > ?", m.ID, false, now).
		Updates(map[string]any{"used": true, "updated_at": now})
	if result.Error != nil {
		return otp.Otp{}, result.Error
	}
	if result.RowsAffected == 0 {
		return otp.Otp{}, otp.ErrNotFound
	}

	m.Used = true
	return pgmodels.ToDomainOtp(m), nil
}
