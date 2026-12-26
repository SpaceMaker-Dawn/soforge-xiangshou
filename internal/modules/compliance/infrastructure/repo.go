package infrastructure

import (
	"context"

	"gorm.io/gorm"

	complianceapp "guard-care/internal/modules/compliance/application"
)

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

const templateColumns = `
	t.id, t.code, t.name, t.version, t.scene, t.content, COALESCE(t.file_id, '') AS file_id,
	t.status, t.effective_from, t.published_at, COALESCE(s.name, '') AS published_by_name,
	(SELECT COUNT(*) FROM contract_instances ci WHERE ci.template_code = t.code AND ci.template_version = t.version AND ci.deleted_at = 0) AS signed_count,
	t.created_at, t.updated_at`

func (r *Repo) List(ctx context.Context, code, status string) ([]complianceapp.TemplateItem, error) {
	where := "t.deleted_at = 0"
	args := []any{}
	if code != "" {
		where += " AND t.code = ?"
		args = append(args, code)
	}
	if status != "" {
		where += " AND t.status = ?"
		args = append(args, status)
	}
	var rows []complianceapp.TemplateItem
	err := r.DB.WithContext(ctx).Raw(`SELECT `+templateColumns+`
		FROM contract_templates t LEFT JOIN staff_users s ON s.id = t.published_by
		WHERE `+where+` ORDER BY t.code ASC, t.created_at DESC, t.id DESC`, args...).Scan(&rows).Error
	return rows, err
}

func (r *Repo) Get(ctx context.Context, id string) (*complianceapp.TemplateItem, error) {
	var rows []complianceapp.TemplateItem
	err := r.DB.WithContext(ctx).Raw(`SELECT `+templateColumns+`
		FROM contract_templates t LEFT JOIN staff_users s ON s.id = t.published_by
		WHERE t.id = ? AND t.deleted_at = 0 LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *Repo) VersionExists(ctx context.Context, code, version, excludeID string) (bool, error) {
	q := "SELECT COUNT(*) FROM contract_templates WHERE code = ? AND version = ? AND deleted_at = 0"
	args := []any{code, version}
	if excludeID != "" {
		q += " AND id <> ?"
		args = append(args, excludeID)
	}
	var n int64
	err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&n).Error
	return n > 0, err
}

func (r *Repo) Insert(ctx context.Context, row *complianceapp.TemplateItem) error {
	return r.DB.WithContext(ctx).Exec(`INSERT INTO contract_templates
		(id, code, name, version, scene, content, status, effective_from, published_at, published_by, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, 'DRAFT', 0, 0, '', ?, ?, 0)`,
		row.ID, row.Code, row.Name, row.Version, row.Scene, row.Content, row.CreatedAt, row.UpdatedAt).Error
}

func (r *Repo) UpdateDraft(ctx context.Context, row *complianceapp.TemplateItem) (bool, error) {
	res := r.DB.WithContext(ctx).Exec(`UPDATE contract_templates SET name = ?, scene = ?, content = ?, updated_at = ?
		WHERE id = ? AND status = 'DRAFT' AND deleted_at = 0`, row.Name, row.Scene, row.Content, row.UpdatedAt, row.ID)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *Repo) Publish(ctx context.Context, id, publishedBy string, now int64) (string, bool, error) {
	archived := ""
	ok := false
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target []struct {
			Code string `gorm:"column:code"`
		}
		if err := tx.Raw("SELECT code FROM contract_templates WHERE id = ? AND deleted_at = 0 FOR UPDATE", id).Scan(&target).Error; err != nil {
			return err
		}
		if len(target) == 0 {
			return nil
		}
		var old []struct {
			ID      string `gorm:"column:id"`
			Version string `gorm:"column:version"`
		}
		if err := tx.Raw(`SELECT id, version FROM contract_templates
			WHERE code = ? AND status = 'PUBLISHED' AND id <> ? AND deleted_at = 0 FOR UPDATE`, target[0].Code, id).Scan(&old).Error; err != nil {
			return err
		}
		if len(old) > 0 {
			archived = old[0].Version
			if err := tx.Exec("UPDATE contract_templates SET status = 'ARCHIVED', updated_at = ? WHERE id = ?", now, old[0].ID).Error; err != nil {
				return err
			}
		}
		res := tx.Exec(`UPDATE contract_templates SET status = 'PUBLISHED', published_at = ?, effective_from = ?, published_by = ?, updated_at = ?
			WHERE id = ? AND status = 'DRAFT' AND deleted_at = 0`, now, now, publishedBy, now, id)
		if res.Error != nil {
			return res.Error
		}
		ok = res.RowsAffected == 1
		return nil
	})
	return archived, ok, err
}
