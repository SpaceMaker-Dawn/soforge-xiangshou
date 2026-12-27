package application

import (
	"context"
	"strings"

	"guard-care/internal/shared/kernel/errs"
)

// CatalogHospital is one hospital option of GET /api/v1/app/catalog/hospitals.
type CatalogHospital struct {
	ID           string  `json:"id"`
	CountyID     string  `json:"countyId"`
	Name         string  `json:"name"`
	Level        string  `json:"level"`
	Address      string  `json:"address"`
	LocationLat  float64 `json:"locationLat"`
	LocationLng  float64 `json:"locationLng"`
	FenceReady   bool    `json:"fenceReady"`
	Status       string  `json:"status"`
	AccessStatus string  `json:"accessStatus"`
	// ServiceItems 不落 SQL 列（ListHospitals 读后派生），必须 gorm:"-"：无标签时 gorm Scan 会
	// 对 []string 字段报 "unsupported data type: &[]" 噪声错误（T4 冒烟 2026-12-27 发现）。
	ServiceItems []string `json:"serviceItems" gorm:"-"`
}

// CatalogSku is one sellable SKU option of GET /api/v1/app/catalog/skus.
type CatalogSku struct {
	SKUCode          string   `json:"skuCode"`
	SKUName          string   `json:"skuName"`
	Category         string   `json:"category"`
	Unit             string   `json:"unit"`
	PriceCents       int64    `json:"priceCents"`
	RequiresCareAide bool     `json:"requiresCareAide"`
	Included         []string `json:"included"`
	Excluded         []string `json:"excluded"`
	ComplianceTips   string   `json:"complianceTips"`
}

// CatalogRepo lists county hospitals and published SKUs. It is defined here and implemented by
// infrastructure (same SQL source as the quote engine, so /app and /mini never diverge).
type CatalogRepo interface {
	ListHospitals(ctx context.Context, countyID string) ([]CatalogHospital, error)
	ListSkus(ctx context.Context, countyID string) ([]CatalogSku, error)
	CountyExists(ctx context.Context, countyID string) (bool, error)
}

// CatalogService backs /api/v1/app/catalog/* (ISS-04 / PRE-8): the same published price book the
// order quote uses, exposed to the customer app. The mini prefix reuses the same service.
type CatalogService struct {
	repo CatalogRepo
}

func NewCatalogService(repo CatalogRepo) *CatalogService { return &CatalogService{repo: repo} }

func catalogValidation(message, field, reason string) error {
	return errs.Validation(message, map[string]any{
		"fields": []map[string]string{{"field": field, "reason": reason}},
	})
}

func (s *CatalogService) Hospitals(ctx context.Context, countyID string) ([]CatalogHospital, error) {
	countyID = strings.TrimSpace(countyID)
	if countyID == "" {
		return nil, catalogValidation("请选择县区", "countyId", "required")
	}
	ok, err := s.repo.CountyExists(ctx, countyID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.NotFound("县区不存在")
	}
	rows, err := s.repo.ListHospitals(ctx, countyID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []CatalogHospital{}
	}
	return rows, nil
}

func (s *CatalogService) Skus(ctx context.Context, countyID string) ([]CatalogSku, error) {
	countyID = strings.TrimSpace(countyID)
	if countyID == "" {
		return nil, catalogValidation("请选择县区", "countyId", "required")
	}
	ok, err := s.repo.CountyExists(ctx, countyID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errs.NotFound("县区不存在")
	}
	rows, err := s.repo.ListSkus(ctx, countyID)
	if err != nil {
		return nil, errs.NotFound("该县区暂未发布价目表")
	}
	if rows == nil {
		rows = []CatalogSku{}
	}
	return rows, nil
}
