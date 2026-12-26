package application

import (
	"context"
	"fmt"
	"strings"

	"guard-care/internal/shared/kernel/clock"
	"guard-care/internal/shared/kernel/errs"
	"guard-care/internal/shared/kernel/id"
)

const (
	quoteTTLMs          = int64(15 * 60 * 1000)
	holidaySurchargeBps = int64(3000) // +30%
	nightSurchargeBps   = int64(5000) // +50%
	maxQuoteQuantity    = 10
)

// QuoteInput is the POST /api/v1/app/quotes request body (same contract as /mini/quotes).
type QuoteInput struct {
	CountyID          string `json:"countyId"`
	SkuCode           string `json:"skuCode"`
	Quantity          int    `json:"quantity"`
	ScheduledStartAt  int64  `json:"scheduledStartAt"`
	IsHoliday         bool   `json:"isHoliday"`
	IsNightEmergency  bool   `json:"isNightEmergency"`
	TransportFeeCents int64  `json:"transportFeeCents"`
}

type QuoteLine struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amountCents"`
}

// QuoteResult is the server-side quote payload (matches Android Quote).
type QuoteResult struct {
	QuoteID    string      `json:"quoteId"`
	CountyID   string      `json:"countyId"`
	SkuCode    string      `json:"skuCode"`
	SkuName    string      `json:"skuName"`
	Lines      []QuoteLine `json:"lines"`
	TotalCents int64       `json:"totalCents"`
	ExpiresAt  int64       `json:"expiresAt"`
}

// NormalizeSKUCode upper-cases SKU codes; Android drafts default to lower-case (e.g. escort_half).
func NormalizeSKUCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func percentOf(base, bps int64) int64 {
	if base <= 0 || bps <= 0 {
		return 0
	}
	return (base*bps + 5000) / 10000
}

type QuoteService struct {
	prices PriceProvider
}

func NewQuoteService(prices PriceProvider) *QuoteService {
	return &QuoteService{prices: prices}
}

// Create computes an authoritative quote from the county's published price book.
func (s *QuoteService) Create(ctx context.Context, in QuoteInput) (*QuoteResult, error) {
	countyID := strings.TrimSpace(in.CountyID)
	if countyID == "" {
		return nil, errs.Validation("请选择服务县区", map[string]any{"fields": []map[string]string{{"field": "countyId", "reason": "required"}}})
	}
	skuCode := NormalizeSKUCode(in.SkuCode)
	if skuCode == "" {
		return nil, errs.Validation("请选择服务项目", map[string]any{"fields": []map[string]string{{"field": "skuCode", "reason": "required"}}})
	}
	quantity := in.Quantity
	if quantity == 0 {
		quantity = 1
	}
	if quantity < 1 || quantity > maxQuoteQuantity {
		return nil, errs.Validation("数量不合法", map[string]any{"fields": []map[string]string{{"field": "quantity", "reason": "must be between 1 and 10"}}})
	}
	if in.ScheduledStartAt <= 0 {
		return nil, errs.Validation("请选择预约时间", map[string]any{"fields": []map[string]string{{"field": "scheduledStartAt", "reason": "required"}}})
	}
	if in.TransportFeeCents < 0 {
		return nil, errs.Validation("交通费不合法", map[string]any{"fields": []map[string]string{{"field": "transportFeeCents", "reason": "must be >= 0"}}})
	}
	price, err := s.prices.GetPublishedPrice(ctx, countyID, skuCode)
	if err != nil {
		return nil, err
	}
	if price == nil {
		return nil, errs.NotFound("该县区暂未开通该服务或尚未发布价目表")
	}
	unit := price.Unit
	if unit == "" {
		unit = "次"
	}
	base := price.PriceCents * int64(quantity)
	lines := make([]QuoteLine, 0, 4)
	lines = append(lines, QuoteLine{Code: "BASE", Label: fmt.Sprintf("%s × %d%s", price.SkuName, quantity, unit), AmountCents: base})
	total := base
	if in.IsHoliday {
		amount := percentOf(base, holidaySurchargeBps)
		lines = append(lines, QuoteLine{Code: "HOLIDAY", Label: "法定节假日服务费（+30%）", AmountCents: amount})
		total += amount
	}
	if in.IsNightEmergency {
		amount := percentOf(base, nightSurchargeBps)
		lines = append(lines, QuoteLine{Code: "NIGHT_EMERGENCY", Label: "夜间急诊服务费（+50%）", AmountCents: amount})
		total += amount
	}
	if in.TransportFeeCents > 0 {
		lines = append(lines, QuoteLine{Code: "TRANSPORT", Label: "车费代收", AmountCents: in.TransportFeeCents})
		total += in.TransportFeeCents
	}
	now := clock.NowMillis()
	return &QuoteResult{
		QuoteID: id.New(), CountyID: countyID,
		SkuCode: price.SkuCode, SkuName: price.SkuName,
		Lines: lines, TotalCents: total, ExpiresAt: now + quoteTTLMs,
	}, nil
}
