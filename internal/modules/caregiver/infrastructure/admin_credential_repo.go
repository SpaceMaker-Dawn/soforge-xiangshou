package infrastructure

import (
	"context"

	"gorm.io/gorm"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	"guard-care/internal/shared/kernel/errs"
)

// adminCredentialColumns is the admin projection of caregiver_credentials. Unlike the接单端 read it
// carries verified_by (the reviewer identity the console must show) and number_enc (decrypted to a
// masked tail in the service, never returned as-is).
const adminCredentialColumns = `id, type, number_enc, issuer, level, note,
	COALESCE(file_id, '') AS file_id, verified, verified_at,
	COALESCE(verified_by, '') AS verified_by, expires_at, created_at, updated_at`

// AdminCaregiverRepo backs the console-side caregiver slice on caregivers / caregiver_accounts /
// caregiver_credentials (migrations/000001_init.sql:45,131 + 000002_order_dispatch.sql:89 + 000009).
type AdminCaregiverRepo struct{ DB *gorm.DB }

func NewAdminCaregiverRepo(db *gorm.DB) *AdminCaregiverRepo { return &AdminCaregiverRepo{DB: db} }

// Caregiver reads the profile row plus its linked login account. The account is LEFT JOINed because an
// onboarding caregiver legitimately has none yet; a soft-deleted account row is ignored the same way a
// soft-deleted caregiver is.
func (r *AdminCaregiverRepo) Caregiver(ctx context.Context, caregiverID string) (*caregiverapp.AdminCaregiverRecord, error) {
	var rows []struct {
		ID              string `gorm:"column:id"`
		Name            string `gorm:"column:name"`
		CountyID        string `gorm:"column:county_id"`
		Status          string `gorm:"column:status"`
		Rating          int    `gorm:"column:rating"`
		CompletedOrders int    `gorm:"column:completed_orders"`
		PhoneEnc        string `gorm:"column:phone_enc"`
		CreatedAt       int64  `gorm:"column:created_at"`
		AccountStatus   string `gorm:"column:account_status"`
		LastLoginAt     int64  `gorm:"column:last_login_at"`
	}
	err := r.DB.WithContext(ctx).
		Raw(`SELECT c.id, c.name, c.county_id, c.status, c.rating, c.completed_orders,
			       c.phone_enc, c.created_at,
			       COALESCE(a.status, '') AS account_status, COALESCE(a.last_login_at, 0) AS last_login_at
		    FROM caregivers c
		    LEFT JOIN caregiver_accounts a ON a.caregiver_id = c.id AND a.deleted_at = 0
		    WHERE c.id = ? AND c.deleted_at = 0
		    LIMIT 1`, caregiverID).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &caregiverapp.AdminCaregiverRecord{
		ID: row.ID, Name: row.Name, CountyID: row.CountyID, Status: row.Status,
		Rating: row.Rating, CompletedOrders: row.CompletedOrders, PhoneEnc: row.PhoneEnc,
		CreatedAt: row.CreatedAt, AccountStatus: row.AccountStatus, LastLoginAt: row.LastLoginAt,
	}, nil
}

func (r *AdminCaregiverRepo) scanCredentials(
	ctx context.Context, sql string, args ...any,
) ([]caregiverapp.AdminCredentialRecord, error) {
	var rows []caregiverapp.AdminCredentialRecord
	if err := r.DB.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CredentialRecords lists every live row of the caregiver, newest first (repo convention), so the
// console sees the rejected attempt next to the row that finally passed.
func (r *AdminCaregiverRepo) CredentialRecords(ctx context.Context, caregiverID string) ([]caregiverapp.AdminCredentialRecord, error) {
	rows, err := r.scanCredentials(ctx,
		`SELECT `+adminCredentialColumns+` FROM caregiver_credentials
		 WHERE caregiver_id = ? AND deleted_at = 0 ORDER BY created_at DESC, id DESC`, caregiverID)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *AdminCaregiverRepo) FindCredential(ctx context.Context, caregiverID, credentialID string) (*caregiverapp.AdminCredentialRecord, error) {
	rows, err := r.scanCredentials(ctx,
		`SELECT `+adminCredentialColumns+` FROM caregiver_credentials
		 WHERE caregiver_id = ? AND id = ? AND deleted_at = 0 LIMIT 1`, caregiverID, credentialID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// InsertCredential writes a 后台补录 row as PENDING_REVIEW: verified=false, verified_at=0 and
// verified_by=NULL, because only the review endpoint may grant validity. file_id is written as NULL
// when absent — the column carries a FK to files and the partial unique index skips NULL rows.
func (r *AdminCaregiverRepo) InsertCredential(ctx context.Context, caregiverID string, row *caregiverapp.AdminCredentialRecord) error {
	var fileID any
	if row.FileID != "" {
		fileID = row.FileID
	}
	err := r.DB.WithContext(ctx).Exec(
		`INSERT INTO caregiver_credentials
		 (id, caregiver_id, type, number_enc, issuer, level, note, file_id,
		  verified, verified_at, verified_by, expires_at, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, FALSE, 0, NULL, ?, ?, ?, 0)`,
		row.ID, caregiverID, row.Type, row.NumberEnc, row.Issuer, row.Level, row.Note, fileID,
		row.ExpiresAt, row.CreatedAt, row.UpdatedAt).Error
	if err != nil && errs.IsUniqueViolation(err) {
		return caregiverapp.ErrCredentialFileTaken
	}
	return err
}

// ApplyVerify is the conditional update that makes the review single-winner: it only lands on a row
// that is still unverified. Two reviewers pressing 通过 on the same credential cannot both succeed.
func (r *AdminCaregiverRepo) ApplyVerify(
	ctx context.Context, caregiverID, credentialID string, u caregiverapp.VerifyStamp,
) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(
		`UPDATE caregiver_credentials
		    SET verified = ?, verified_at = ?, verified_by = ?, expires_at = ?, updated_at = ?
		  WHERE caregiver_id = ? AND id = ? AND deleted_at = 0 AND verified = FALSE`,
		u.Approved, u.Now, u.VerifiedBy, u.ExpiresAt, u.Now, caregiverID, credentialID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
