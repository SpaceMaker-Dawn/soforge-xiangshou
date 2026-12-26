package infrastructure

import (
	"context"

	"gorm.io/gorm"

	settlementapp "guard-care/internal/modules/settlement/application"
	"guard-care/internal/shared/kernel/errs"
)

// platform_fee_settings (migrations/000017) is the single live row that decides how much of a gross
// amount belongs to the platform. Both the ledger accrual and the caregiver earnings view reach it
// through this repository (the order module gets the same object via internal/bootstrap/app.go), so a
// console adjustment changes both ends at once — there is no second rate to keep in sync.

func (r *Repo) CurrentFee(ctx context.Context) (*settlementapp.FeeSetting, error) {
	var rows []struct {
		ID             string `gorm:"column:id"`
		PlatformFeeBps int    `gorm:"column:platform_fee_bps"`
		Note           string `gorm:"column:note"`
		UpdatedBy      string `gorm:"column:updated_by"`
		UpdatedByName  string `gorm:"column:updated_by_name"`
		CreatedAt      int64  `gorm:"column:created_at"`
		UpdatedAt      int64  `gorm:"column:updated_at"`
	}
	err := r.DB.WithContext(ctx).Raw(`
		SELECT f.id, f.platform_fee_bps, f.note, f.updated_by, COALESCE(s.name, '') AS updated_by_name,
		       f.created_at, f.updated_at
		FROM platform_fee_settings f
		LEFT JOIN staff_users s ON s.id = f.updated_by
		WHERE f.deleted_at = 0
		ORDER BY f.created_at DESC, f.id DESC
		LIMIT 1`).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	return &settlementapp.FeeSetting{
		ID: row.ID, PlatformFeeBps: row.PlatformFeeBps, Note: row.Note,
		UpdatedBy: row.UpdatedBy, UpdatedByName: row.UpdatedByName,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

// SaveFee appends the new live row and soft-deletes the previous one in a single transaction.
// prevID is empty for the first adjustment (bootstrap seed or a console write on an empty table).
// A concurrent writer loses on uq_platform_fee_active and is reported as settlementapp.ErrFeeRowTaken,
// which the console renders as 40900「已被其他人调整」rather than a 50000.
func (r *Repo) SaveFee(ctx context.Context, next *settlementapp.FeeSetting, prevID string, now int64) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if prevID != "" {
			if err := tx.Exec(
				`UPDATE platform_fee_settings SET deleted_at = ?, updated_at = ?
				 WHERE id = ? AND deleted_at = 0`, now, now, prevID).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(
			`INSERT INTO platform_fee_settings
			 (id, platform_fee_bps, note, updated_by, active_key, created_at, updated_at, deleted_at)
			 VALUES (?, ?, ?, ?, 1, ?, ?, 0)`,
			next.ID, next.PlatformFeeBps, next.Note, next.UpdatedBy,
			next.CreatedAt, next.UpdatedAt).Error; err != nil {
			if errs.IsUniqueViolation(err) {
				return settlementapp.ErrFeeRowTaken
			}
			return err
		}
		return nil
	})
}
