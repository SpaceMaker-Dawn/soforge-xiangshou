// Package infrastructure is the persistence layer of the platform slices (files today).
// Statements are written out (no AutoMigrate, no ORM entity) so the column list of every INSERT is
// visible and lockable against migrations/000009_caregiver_files.up.sql.
package infrastructure

import (
	"context"
	"strings"

	app "guard-care/internal/modules/platform/application"
	"guard-care/internal/shared/kernel/errs"

	"gorm.io/gorm"
)

type FileRepo struct{ DB *gorm.DB }

func NewFileRepo(db *gorm.DB) *FileRepo { return &FileRepo{DB: db} }

// filesColumns is the live column list of the INSERT below; the repository test asserts it equals the
// CREATE TABLE column list in the migration, which is what catches a dropped column.
var filesColumns = []string{
	"id", "object_key", "purpose", "owner_actor_type", "owner_id", "content_type",
	"size_bytes", "verified", "status", "expires_at", "created_at", "updated_at", "deleted_at",
}

func (r *FileRepo) Insert(ctx context.Context, row *app.FileRow) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(filesColumns)), ", ")
	sql := `INSERT INTO files (` + strings.Join(filesColumns, ", ") + `) VALUES (` + placeholders + `)`
	res := r.DB.WithContext(ctx).Exec(sql,
		row.ID, row.ObjectKey, row.Purpose, row.OwnerActorType, row.OwnerID, row.ContentType,
		row.SizeBytes, row.Verified, row.Status, row.ExpiresAt,
		row.CreatedAt, row.UpdatedAt, 0,
	)
	if res.Error != nil {
		if errs.IsUniqueViolation(res.Error) {
			// object_key is derived from the row id, so a collision is a duplicate presign of the same id.
			return errs.Conflict("文件登记已存在，请重新申请上传")
		}
		return res.Error
	}
	return nil
}

func (r *FileRepo) FindByID(ctx context.Context, id string) (*app.FileRow, error) {
	rows := make([]app.FileRow, 0, 1)
	err := r.DB.WithContext(ctx).Raw(
		`SELECT id, object_key, purpose, owner_actor_type, owner_id, content_type,
		        size_bytes, verified, status, expires_at, created_at, updated_at
		 FROM files WHERE id = ? AND deleted_at = 0`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// MarkActive is the conditional update behind "verified by the server": it only applies while the row
// is still PENDING, so a racing second complete cannot re-verify an object or move an EXPIRED row.
func (r *FileRepo) MarkActive(ctx context.Context, fileID string, sizeBytes int64, contentType string, nowMs int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(
		`UPDATE files SET status = 'ACTIVE', verified = true, size_bytes = ?, content_type = ?, updated_at = ?
		 WHERE id = ? AND status = 'PENDING' AND deleted_at = 0`,
		sizeBytes, contentType, nowMs, fileID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *FileRepo) MarkState(ctx context.Context, fileID, status string, nowMs int64) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(
		`UPDATE files SET status = ?, verified = false, updated_at = ?
		 WHERE id = ? AND status = 'PENDING' AND deleted_at = 0`,
		status, nowMs, fileID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
