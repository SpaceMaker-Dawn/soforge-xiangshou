package infrastructure

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"

	catalogapp "guard-care/internal/modules/catalog/application"
	"guard-care/internal/shared/kernel/id"
)

func newID() string { return id.New() }

func (r *Repo) ListPriceBooks(ctx context.Context, countyID, status, cursor string, limit int) ([]catalogapp.PriceBookRow, string, bool, error) {
	where := "pb.deleted_at = 0"
	args := []any{}
	if countyID != "" {
		where += " AND pb.county_id = ?"
		args = append(args, countyID)
	}
	if status != "" {
		where += " AND pb.status = ?"
		args = append(args, status)
	}
	if cursor != "" {
		var curs []struct {
			CreatedAt int64  `gorm:"column:created_at"`
			ID        string `gorm:"column:id"`
		}
		if err := r.DB.WithContext(ctx).Table("price_books").Select("created_at, id").Where("id = ?", cursor).Limit(1).Scan(&curs).Error; err != nil {
			return nil, "", false, err
		}
		if len(curs) == 1 {
			where += " AND (pb.created_at < ? OR (pb.created_at = ? AND pb.id < ?))"
			args = append(args, curs[0].CreatedAt, curs[0].CreatedAt, curs[0].ID)
		}
	}
	args = append(args, limit+1)
	var rows []catalogapp.PriceBookRow
	err := r.DB.WithContext(ctx).Raw(`
		SELECT pb.id, pb.county_id, COALESCE(c.name, '') AS county_name, pb.version, pb.status,
		       pb.effective_from, pb.published_at, pb.created_at, pb.updated_at,
		       (SELECT COUNT(*) FROM price_book_items i WHERE i.price_book_id = pb.id AND i.deleted_at = 0) AS item_count
		FROM price_books pb
		LEFT JOIN counties c ON c.id = pb.county_id AND c.deleted_at = 0
		WHERE `+where+`
		ORDER BY pb.created_at DESC, pb.id DESC LIMIT ?`, args...).Scan(&rows).Error
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	next := ""
	if hasMore && len(rows) > 0 {
		next = rows[len(rows)-1].ID
	}
	return rows, next, hasMore, nil
}

func (r *Repo) GetPriceBook(ctx context.Context, id string) (*catalogapp.PriceBookDetail, error) {
	var rows []catalogapp.PriceBookRow
	err := r.DB.WithContext(ctx).Raw(`
		SELECT pb.id, pb.county_id, COALESCE(c.name, '') AS county_name, pb.version, pb.status,
		       pb.effective_from, pb.published_at, pb.created_at, pb.updated_at,
		       (SELECT COUNT(*) FROM price_book_items i WHERE i.price_book_id = pb.id AND i.deleted_at = 0) AS item_count
		FROM price_books pb
		LEFT JOIN counties c ON c.id = pb.county_id AND c.deleted_at = 0
		WHERE pb.id = ? AND pb.deleted_at = 0 LIMIT 1`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	detail := &catalogapp.PriceBookDetail{PriceBookRow: rows[0], Items: []catalogapp.PriceBookItem{}, Rules: []catalogapp.SurchargeRule{}}
	var items []struct {
		SkuCode    string `gorm:"column:sku_code"`
		SkuName    string `gorm:"column:sku_name"`
		PriceCents int64  `gorm:"column:price_cents"`
		Included   string `gorm:"column:included"`
		Excluded   string `gorm:"column:excluded"`
	}
	if err := r.DB.WithContext(ctx).Raw(`
		SELECT i.sku_code, COALESCE(s.name, '') AS sku_name, i.price_cents,
		       i.included::text AS included, i.excluded::text AS excluded
		FROM price_book_items i
		LEFT JOIN service_skus s ON s.code = i.sku_code AND s.deleted_at = 0
		WHERE i.price_book_id = ? AND i.deleted_at = 0 ORDER BY i.sku_code ASC`, id).Scan(&items).Error; err != nil {
		return nil, err
	}
	for _, it := range items {
		row := catalogapp.PriceBookItem{SkuCode: it.SkuCode, SkuName: it.SkuName, PriceCents: it.PriceCents}
		_ = json.Unmarshal([]byte(it.Included), &row.Included)
		_ = json.Unmarshal([]byte(it.Excluded), &row.Excluded)
		if row.Included == nil {
			row.Included = []string{}
		}
		if row.Excluded == nil {
			row.Excluded = []string{}
		}
		detail.Items = append(detail.Items, row)
	}
	var rules []struct {
		Type      string `gorm:"column:type"`
		ValueBps  int    `gorm:"column:value_bps"`
		FlatCents int64  `gorm:"column:flat_cents"`
		Config    string `gorm:"column:config"`
	}
	if err := r.DB.WithContext(ctx).Raw(`
		SELECT type, value_bps, flat_cents, config::text AS config
		FROM surcharge_rules WHERE price_book_id = ? AND deleted_at = 0 ORDER BY type ASC`, id).Scan(&rules).Error; err != nil {
		return nil, err
	}
	for _, ru := range rules {
		row := catalogapp.SurchargeRule{Type: ru.Type, ValueBps: ru.ValueBps, FlatCents: ru.FlatCents, Config: map[string]any{}}
		_ = json.Unmarshal([]byte(ru.Config), &row.Config)
		detail.Rules = append(detail.Rules, row)
	}
	return detail, nil
}

func (r *Repo) ActiveSKUs(ctx context.Context) ([]catalogapp.PriceBookItem, error) {
	var rows []struct {
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	if err := r.DB.WithContext(ctx).Raw("SELECT code, name FROM service_skus WHERE status = 'ACTIVE' AND deleted_at = 0 ORDER BY code").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]catalogapp.PriceBookItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, catalogapp.PriceBookItem{SkuCode: row.Code, SkuName: row.Name})
	}
	return out, nil
}

func (r *Repo) CountyExists(ctx context.Context, countyID string) (bool, error) {
	var n int64
	err := r.DB.WithContext(ctx).Raw("SELECT COUNT(*) FROM counties WHERE id = ? AND deleted_at = 0", countyID).Scan(&n).Error
	return n > 0, err
}

func (r *Repo) VersionExists(ctx context.Context, countyID, version, excludeID string) (bool, error) {
	var n int64
	q := "SELECT COUNT(*) FROM price_books WHERE county_id = ? AND version = ? AND deleted_at = 0"
	args := []any{countyID, version}
	if excludeID != "" {
		q += " AND id <> ?"
		args = append(args, excludeID)
	}
	err := r.DB.WithContext(ctx).Raw(q, args...).Scan(&n).Error
	return n > 0, err
}

func jsonBytes(v any) []byte {
	b, _ := json.Marshal(v)
	if b == nil {
		return []byte("[]")
	}
	return b
}

func (r *Repo) CreatePriceBook(ctx context.Context, row *catalogapp.PriceBookRow, items []catalogapp.PriceBookItem, rules []catalogapp.SurchargeRule) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO price_books (id, county_id, version, status, effective_from, published_at, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, 'DRAFT', ?, 0, ?, ?, 0)`, row.ID, row.CountyID, row.Version, row.EffectiveFrom, row.CreatedAt, row.UpdatedAt).Error; err != nil {
			return err
		}
		for _, it := range items {
			if err := tx.Exec(`INSERT INTO price_book_items (id, price_book_id, sku_code, price_cents, included, excluded, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, 0)`, newID(), row.ID, it.SkuCode, it.PriceCents, string(jsonBytes(it.Included)), string(jsonBytes(it.Excluded)), row.CreatedAt, row.CreatedAt).Error; err != nil {
				return err
			}
		}
		for _, ru := range rules {
			if err := tx.Exec(`INSERT INTO surcharge_rules (id, price_book_id, type, value_bps, flat_cents, config, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?::jsonb, ?, ?, 0)`, newID(), row.ID, ru.Type, ru.ValueBps, ru.FlatCents, string(jsonBytes(ru.Config)), row.CreatedAt, row.CreatedAt).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repo) UpdatePriceBook(ctx context.Context, row *catalogapp.PriceBookDetail) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE price_books SET effective_from = ?, updated_at = ? WHERE id = ? AND status = 'DRAFT' AND deleted_at = 0`,
			row.EffectiveFrom, row.UpdatedAt, row.ID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE price_book_items SET deleted_at = ? WHERE price_book_id = ? AND deleted_at = 0`, row.UpdatedAt, row.ID).Error; err != nil {
			return err
		}
		for _, it := range row.Items {
			if err := tx.Exec(`INSERT INTO price_book_items (id, price_book_id, sku_code, price_cents, included, excluded, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, 0)`, newID(), row.ID, it.SkuCode, it.PriceCents, string(jsonBytes(it.Included)), string(jsonBytes(it.Excluded)), row.UpdatedAt, row.UpdatedAt).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`UPDATE surcharge_rules SET deleted_at = ? WHERE price_book_id = ? AND deleted_at = 0`, row.UpdatedAt, row.ID).Error; err != nil {
			return err
		}
		for _, ru := range row.Rules {
			if err := tx.Exec(`INSERT INTO surcharge_rules (id, price_book_id, type, value_bps, flat_cents, config, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?::jsonb, ?, ?, 0)`, newID(), row.ID, ru.Type, ru.ValueBps, ru.FlatCents, string(jsonBytes(ru.Config)), row.UpdatedAt, row.UpdatedAt).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repo) PublishPriceBook(ctx context.Context, id string, now int64) (string, error) {
	archived := ""
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target []struct {
			CountyID string `gorm:"column:county_id"`
		}
		if err := tx.Raw("SELECT county_id FROM price_books WHERE id = ? AND deleted_at = 0 FOR UPDATE", id).Scan(&target).Error; err != nil {
			return err
		}
		if len(target) == 0 {
			return catalogapp.ErrPriceBookNotDraft
		}
		var old []struct {
			ID      string `gorm:"column:id"`
			Version string `gorm:"column:version"`
		}
		if err := tx.Raw("SELECT id, version FROM price_books WHERE county_id = ? AND status = 'PUBLISHED' AND id <> ? AND deleted_at = 0 FOR UPDATE", target[0].CountyID, id).Scan(&old).Error; err != nil {
			return err
		}
		if len(old) > 0 {
			archived = old[0].Version
			if err := tx.Exec("UPDATE price_books SET status = 'ARCHIVED', updated_at = ? WHERE id = ?", now, old[0].ID).Error; err != nil {
				return err
			}
		}
		res := tx.Exec("UPDATE price_books SET status = 'PUBLISHED', published_at = ?, updated_at = ? WHERE id = ? AND status = 'DRAFT' AND deleted_at = 0", now, now, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return catalogapp.ErrPriceBookNotDraft
		}
		return nil
	})
	return archived, err
}
