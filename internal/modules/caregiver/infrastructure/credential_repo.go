package infrastructure

import (
	"context"

	"gorm.io/gorm"

	caregiverapp "guard-care/internal/modules/caregiver/application"
	"guard-care/internal/shared/kernel/errs"
)

// CredentialRepo backs the caregiver credential slice on caregiver_credentials
// (migrations/000002_order_dispatch.up.sql:89 plus the note column added by 000009).
type CredentialRepo struct{ DB *gorm.DB }

func NewCredentialRepo(db *gorm.DB) *CredentialRepo { return &CredentialRepo{DB: db} }

// ListByCaregiver returns every live row newest-first. The self list shows 待审核 rows alongside the
// verified ones (that is the point of the screen), so there is no verified filter here; the service
// picks the display state. `number_enc` is deliberately not selected.
func (r *CredentialRepo) ListByCaregiver(ctx context.Context, caregiverID string) ([]caregiverapp.CredentialRow, error) {
	var rows []caregiverapp.CredentialRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT id, type, issuer, level, note, COALESCE(file_id, '') AS file_id,
		          verified, verified_at, expires_at, created_at, updated_at
		   FROM caregiver_credentials
		   WHERE caregiver_id = ? AND deleted_at = 0
		   ORDER BY created_at DESC, id DESC`, caregiverID).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// FindByFile is the duplicate-submission guard: the same uploaded photo may only be in the review
// queue once per caregiver.
func (r *CredentialRepo) FindByFile(ctx context.Context, caregiverID, fileID string) (*caregiverapp.CredentialRow, error) {
	var rows []caregiverapp.CredentialRow
	err := r.DB.WithContext(ctx).
		Raw(`SELECT id, type, issuer, level, note, COALESCE(file_id, '') AS file_id,
		          verified, verified_at, expires_at, created_at, updated_at
		   FROM caregiver_credentials
		   WHERE caregiver_id = ? AND file_id = ? AND deleted_at = 0
		   ORDER BY created_at DESC, id DESC
		   LIMIT 1`, caregiverID, fileID).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// Insert records a submission as 待人工审核. verified/verified_at stay false/0 and expires_at stays 0
// by construction: the caller (application layer) has already refused any client-supplied verdict.
// The unique index on (caregiver_id, file_id) is the last line of defence against a double submit.
func (r *CredentialRepo) Insert(ctx context.Context, caregiverID string, row *caregiverapp.CredentialRow) error {
	res := r.DB.WithContext(ctx).Exec(
		`INSERT INTO caregiver_credentials
		 (id, caregiver_id, type, note, file_id, verified, verified_at, expires_at, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, FALSE, 0, 0, ?, ?, 0)`,
		row.ID, caregiverID, row.Type, row.Note, row.FileID, row.CreatedAt, row.UpdatedAt)
	if res.Error != nil {
		if errs.IsUniqueViolation(res.Error) {
			// Lost a race with the same (caregiver, fileId): the other submission is the answer.
			return errs.Conflict("该资质照片已提交，正在县站审核中")
		}
		return res.Error
	}
	return nil
}
