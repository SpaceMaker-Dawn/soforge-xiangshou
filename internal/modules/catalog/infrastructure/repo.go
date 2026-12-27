package infrastructure

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"

	catalogapp "guard-care/internal/modules/catalog/application"
)

type Repo struct{ DB *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{DB: db} }

func (r *Repo) GetPublishedPrice(ctx context.Context, countyID, skuCode string) (*catalogapp.PriceQuote, error) {
	var rows []struct {
		PriceBookID      string `gorm:"column:price_book_id"`
		PriceBookVersion string `gorm:"column:price_book_version"`
		SkuCode          string `gorm:"column:sku_code"`
		SkuName          string `gorm:"column:sku_name"`
		Category         string `gorm:"column:category"`
		Unit             string `gorm:"column:unit"`
		PriceCents       int64  `gorm:"column:price_cents"`
		RequiresCareAide bool   `gorm:"column:requires_care_aide"`
		Included         string `gorm:"column:included"`
		Excluded         string `gorm:"column:excluded"`
	}
	const q = `
SELECT pb.id AS price_book_id, pb.version AS price_book_version,
       s.code AS sku_code, s.name AS sku_name, s.category, s.unit,
       i.price_cents, s.requires_care_aide,
       i.included::text AS included, i.excluded::text AS excluded
FROM price_books pb
JOIN price_book_items i ON i.price_book_id = pb.id AND i.deleted_at = 0
JOIN service_skus s ON s.code = i.sku_code AND s.deleted_at = 0 AND s.status = 'ACTIVE'
WHERE pb.county_id = ? AND pb.status = 'PUBLISHED' AND pb.deleted_at = 0 AND i.sku_code = ?
ORDER BY pb.published_at DESC, pb.created_at DESC
LIMIT 1`
	if err := r.DB.WithContext(ctx).Raw(q, countyID, skuCode).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	quote := &catalogapp.PriceQuote{
		PriceBookID: row.PriceBookID, PriceBookVersion: row.PriceBookVersion,
		SkuCode: row.SkuCode, SkuName: row.SkuName, Category: row.Category, Unit: row.Unit,
		PriceCents: row.PriceCents, RequiresCareAide: row.RequiresCareAide,
	}
	_ = json.Unmarshal([]byte(row.Included), &quote.Included)
	_ = json.Unmarshal([]byte(row.Excluded), &quote.Excluded)
	return quote, nil
}

// ListActiveCounties returns ACTIVE, non-deleted counties ordered by code for public meta config.
func (r *Repo) ListActiveCounties(ctx context.Context) ([]catalogapp.CountyInfo, error) {
	var rows []struct {
		ID   string `gorm:"column:id"`
		Code string `gorm:"column:code"`
		Name string `gorm:"column:name"`
	}
	err := r.DB.WithContext(ctx).
		Raw("SELECT id, code, name FROM counties WHERE status = 'ACTIVE' AND deleted_at = 0 ORDER BY code ASC, id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]catalogapp.CountyInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, catalogapp.CountyInfo{ID: row.ID, Code: row.Code, Name: row.Name})
	}
	return out, nil
}

func (r *Repo) SKURequiresCareAide(ctx context.Context, skuCode string) (bool, error) {
	var rows []struct {
		RequiresCareAide bool `gorm:"column:requires_care_aide"`
	}
	err := r.DB.WithContext(ctx).
		Raw("SELECT requires_care_aide FROM service_skus WHERE code = ? AND deleted_at = 0 AND status = 'ACTIVE' LIMIT 1", skuCode).
		Scan(&rows).Error
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	return rows[0].RequiresCareAide, nil
}

// ListHospitals lists county hospitals (status ACTIVE first) with fence readiness derived from
// coordinates (missing 0/0 means check-in geofence is unavailable, matching 43011 semantics).
// T4 真库冒烟修复（2026-12-27）：status 直接输出 hospitals.status 原文本（'ACTIVE' 等），
// 不再用布尔表达式覆盖列名——原 `(status = 'ACTIVE') AS status` 扫进 string DTO 会变成
// 字面量 "true"，客户端拿不到状态枚举；ACTIVE 优先排序改用显式表达式，不再借用输出别名。
func (r *Repo) ListHospitals(ctx context.Context, countyID string) ([]catalogapp.CatalogHospital, error) {
	var rows []catalogapp.CatalogHospital
	err := r.DB.WithContext(ctx).Raw(`SELECT id, county_id, name, level, address,
		location_lat AS location_lat, location_lng AS location_lng,
		status, ''::text AS access_status
		FROM hospitals WHERE county_id = ? AND deleted_at = 0
		ORDER BY (status = 'ACTIVE') DESC, name ASC`, countyID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].FenceReady = rows[i].LocationLat != 0 || rows[i].LocationLng != 0
		if !rows[i].FenceReady {
			rows[i].AccessStatus = "FENCE_PENDING"
		} else {
			rows[i].AccessStatus = "APPROVED"
		}
		if rows[i].ServiceItems == nil {
			rows[i].ServiceItems = []string{}
		}
	}
	return rows, nil
}

// ListSkus returns the published price book items of the county (same query shape as the quote read).
func (r *Repo) ListSkus(ctx context.Context, countyID string) ([]catalogapp.CatalogSku, error) {
	var rows []struct {
		SKUCode          string `gorm:"column:sku_code"`
		SKUName          string `gorm:"column:sku_name"`
		Category         string `gorm:"column:category"`
		Unit             string `gorm:"column:unit"`
		PriceCents       int64  `gorm:"column:price_cents"`
		RequiresCareAide bool   `gorm:"column:requires_care_aide"`
		Included         string `gorm:"column:included"`
		Excluded         string `gorm:"column:excluded"`
	}
	// T4 真库冒烟修复（2026-12-27）：service_skus 表没有 sort_order 列（见 000001_init.up.sql），
	// 原 `ORDER BY s.sort_order ASC` 在真 PostgreSQL 上报 column does not exist，被应用层统一
	// 映射成 40400「该县区暂未发布价目表」——假件单测全绿看不见，只有真库联调才暴露。
	// 排序语义改为与 GetPublishedPrice 同源的 `category, code`。
	err := r.DB.WithContext(ctx).Raw(`
		SELECT s.code AS sku_code, s.name AS sku_name, s.category, s.unit,
		       i.price_cents, s.requires_care_aide, i.included::text AS included, i.excluded::text AS excluded
		FROM price_books pb
		JOIN price_book_items i ON i.price_book_id = pb.id AND i.deleted_at = 0
		JOIN service_skus s ON s.code = i.sku_code AND s.deleted_at = 0 AND s.status = 'ACTIVE'
		WHERE pb.county_id = ? AND pb.status = 'PUBLISHED' AND pb.deleted_at = 0
		  AND pb.id = (SELECT id FROM price_books WHERE county_id = ? AND status = 'PUBLISHED' AND deleted_at = 0
		               ORDER BY published_at DESC, created_at DESC LIMIT 1)
		ORDER BY s.category ASC, s.code ASC`, countyID, countyID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]catalogapp.CatalogSku, 0, len(rows))
	for _, v := range rows {
		sku := catalogapp.CatalogSku{
			SKUCode: v.SKUCode, SKUName: v.SKUName, Category: v.Category, Unit: v.Unit,
			PriceCents: v.PriceCents, RequiresCareAide: v.RequiresCareAide,
			Included: decodeJSONStringArray(v.Included), Excluded: decodeJSONStringArray(v.Excluded),
			ComplianceTips: "服务内容以合同与告知同意书为准；平台不提供医疗建议、不替代医生诊疗。",
		}
		out = append(out, sku)
	}
	return out, nil
}

func decodeJSONStringArray(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err != nil || arr == nil {
		return []string{}
	}
	return arr
}
