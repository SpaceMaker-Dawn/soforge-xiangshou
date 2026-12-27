package infrastructure

import (
	"context"

	"gorm.io/gorm"
)

// CaregiverAccountAdminRepo is the IAM-owned write surface for caregiver_accounts. It backs
// application.CaregiverAccountProvisioner, which the caregiver module reaches through its own port;
// this keeps all writes to caregiver_accounts inside the IAM module.
type CaregiverAccountAdminRepo struct{ DB *gorm.DB }

func NewCaregiverAccountAdminRepo(db *gorm.DB) *CaregiverAccountAdminRepo {
	return &CaregiverAccountAdminRepo{DB: db}
}

func (r *CaregiverAccountAdminRepo) InsertPendingAccount(ctx context.Context, id, caregiverID, phoneHash, phoneEnc string, now int64) error {
	return r.DB.WithContext(ctx).Exec(`INSERT INTO caregiver_accounts
		(id, caregiver_id, phone_hash, phone_enc, password_hash, status, activated_at, last_login_at, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, '', 'PENDING_ACTIVATION', 0, 0, ?, ?, 0)`,
		id, caregiverID, phoneHash, phoneEnc, now, now).Error
}

func (r *CaregiverAccountAdminRepo) UpdateStatusByCaregiver(ctx context.Context, caregiverID, status string, now int64) error {
	return r.DB.WithContext(ctx).Exec(
		"UPDATE caregiver_accounts SET status = ?, updated_at = ? WHERE caregiver_id = ? AND deleted_at = 0",
		status, now, caregiverID).Error
}
