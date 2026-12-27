package infrastructure

import (
	"context"

	"gorm.io/gorm"

	"guard-care/internal/modules/iam/domain"
)

// CaregiverAccountRepo reads caregiver_accounts (the CAREGIVER login identity) plus the linked
// caregiver archive. A段 authenticates existing onboarding-created accounts only, so it needs no inserts.
type CaregiverAccountRepo struct{ DB *gorm.DB }

func NewCaregiverAccountRepo(db *gorm.DB) *CaregiverAccountRepo { return &CaregiverAccountRepo{DB: db} }

const caregiverAccountSelect = `
	SELECT a.id, a.caregiver_id, a.password_hash, a.phone_enc, a.phone_hash, a.status,
	       COALESCE(a.activated_at, 0) AS activated_at, COALESCE(a.last_login_at, 0) AS last_login_at,
	       COALESCE(a.failed_attempts, 0) AS failed_attempts, COALESCE(a.locked_until, 0) AS locked_until,
	       a.created_at, a.updated_at, a.deleted_at
	FROM caregiver_accounts a`

func (r *CaregiverAccountRepo) scanOne(db *gorm.DB, sql string, args ...any) (*domain.CaregiverAccount, error) {
	rows := make([]domain.CaregiverAccount, 0, 1)
	if err := db.Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *CaregiverAccountRepo) IncrementLoginFailure(ctx context.Context, accountID string, now, lockUntil int64) error {
	return r.DB.WithContext(ctx).Exec(
		`UPDATE caregiver_accounts SET failed_attempts = COALESCE(failed_attempts, 0) + 1,
			locked_until = CASE WHEN COALESCE(failed_attempts, 0) + 1 >= 5 THEN ? ELSE COALESCE(locked_until, 0) END,
			updated_at = ? WHERE id = ? AND deleted_at = 0`,
		lockUntil, now, accountID).Error
}

func (r *CaregiverAccountRepo) ResetLoginFailure(ctx context.Context, accountID string, now int64) error {
	return r.DB.WithContext(ctx).Exec(
		`UPDATE caregiver_accounts SET failed_attempts = 0, locked_until = 0, updated_at = ? WHERE id = ? AND deleted_at = 0`,
		now, accountID).Error
}

func (r *CaregiverAccountRepo) SetPasswordAndActivate(ctx context.Context, accountID, passwordHash string, now int64, activate bool) error {
	if activate {
		return r.DB.WithContext(ctx).Exec(
			`UPDATE caregiver_accounts SET password_hash = ?, status = 'ACTIVE', activated_at = ?,
				failed_attempts = 0, locked_until = 0, updated_at = ?
			 WHERE id = ? AND deleted_at = 0 AND status = 'PENDING_ACTIVATION'`,
			passwordHash, now, now, accountID).Error
	}
	return r.DB.WithContext(ctx).Exec(
		`UPDATE caregiver_accounts SET password_hash = ?, failed_attempts = 0, locked_until = 0, updated_at = ?
		 WHERE id = ? AND deleted_at = 0`,
		passwordHash, now, accountID).Error
}

func (r *CaregiverAccountRepo) FindByPhoneHash(ctx context.Context, phoneHash string) (*domain.CaregiverAccount, error) {
	if phoneHash == "" {
		return nil, nil
	}
	return r.scanOne(r.DB.WithContext(ctx), caregiverAccountSelect+" WHERE a.phone_hash = ? AND a.deleted_at = 0 LIMIT 1", phoneHash)
}

func (r *CaregiverAccountRepo) FindByID(ctx context.Context, id string) (*domain.CaregiverAccount, error) {
	if id == "" {
		return nil, nil
	}
	return r.scanOne(r.DB.WithContext(ctx), caregiverAccountSelect+" WHERE a.id = ? AND a.deleted_at = 0 LIMIT 1", id)
}

// TouchLogin records the successful login instant without rewriting onboarding columns.
func (r *CaregiverAccountRepo) TouchLogin(ctx context.Context, accountID string, nowMs int64) error {
	if accountID == "" {
		return nil
	}
	return r.DB.WithContext(ctx).Exec(
		"UPDATE caregiver_accounts SET last_login_at = ?, updated_at = ? WHERE id = ? AND deleted_at = 0",
		nowMs, nowMs, accountID).Error
}

type caregiverProfileRow struct {
	AccountID       string `gorm:"column:account_id"`
	CaregiverID     string `gorm:"column:caregiver_id"`
	Name            string `gorm:"column:name"`
	CountyID        string `gorm:"column:county_id"`
	CountyName      string `gorm:"column:county_name"`
	CaregiverStatus string `gorm:"column:caregiver_status"`
	CaregiverDelAt  int64  `gorm:"column:caregiver_deleted_at"`
}

// FindProfile joins the linked caregiver archive so the session resolver can reject an account whose
// caregiver row is missing or soft-deleted, and so operator_name snapshots use the real display name.
func (r *CaregiverAccountRepo) FindProfile(ctx context.Context, accountID string) (*domain.CaregiverProfile, error) {
	if accountID == "" {
		return nil, nil
	}
	rows := make([]caregiverProfileRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(`
		SELECT a.id AS account_id, a.caregiver_id, COALESCE(c.name, '') AS name,
		       COALESCE(c.county_id, '') AS county_id, COALESCE(ct.name, '') AS county_name,
		       COALESCE(c.status, '') AS caregiver_status, COALESCE(c.deleted_at, 0) AS caregiver_deleted_at
		FROM caregiver_accounts a
		LEFT JOIN caregivers c ON c.id = a.caregiver_id
		LEFT JOIN counties ct ON ct.id = c.county_id AND ct.deleted_at = 0
		WHERE a.id = ? AND a.deleted_at = 0
		ORDER BY a.created_at ASC
		LIMIT 1`, accountID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	return &domain.CaregiverProfile{
		AccountID: row.AccountID, CaregiverID: row.CaregiverID, Name: row.Name,
		CountyID: row.CountyID, CountyName: row.CountyName,
		CaregiverStatus: row.CaregiverStatus, CaregiverDelAt: row.CaregiverDelAt,
	}, nil
}
