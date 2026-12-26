package application

import (
	"context"
	"testing"

	"guard-care/internal/shared/kernel/errs"
)

type fakePrices struct {
	q *PriceQuote
}

func (f fakePrices) GetPublishedPrice(context.Context, string, string) (*PriceQuote, error) {
	return f.q, nil
}

func (f fakePrices) SKURequiresCareAide(context.Context, string) (bool, error) { return false, nil }

func TestNormalizeSKUCode(t *testing.T) {
	if got := NormalizeSKUCode(" escort_half "); got != "ESCORT_HALF" {
		t.Fatalf("got %q", got)
	}
}

func TestQuoteServiceCreateHolidaySurcharge(t *testing.T) {
	svc := NewQuoteService(fakePrices{q: &PriceQuote{
		PriceBookID: "pb1", PriceBookVersion: "v1", SkuCode: "ESCORT_HALF", SkuName: "基础半天陪诊",
		Unit: "次", PriceCents: 12800,
	}})
	res, err := svc.Create(context.Background(), QuoteInput{
		CountyID: "c1", SkuCode: "escort_half", ScheduledStartAt: 1766632800000, IsHoliday: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SkuCode != "ESCORT_HALF" || len(res.Lines) != 2 || res.Lines[1].Code != "HOLIDAY" || res.Lines[1].AmountCents != 3840 || res.TotalCents != 16640 {
		t.Fatalf("unexpected quote: %+v", res)
	}
	if res.QuoteID == "" || res.ExpiresAt <= 0 {
		t.Fatalf("quote id/expiry missing: %+v", res)
	}
}

func TestQuoteServiceCreateNightAndTransport(t *testing.T) {
	svc := NewQuoteService(fakePrices{q: &PriceQuote{
		SkuCode: "ESCORT_HALF", SkuName: "基础半天陪诊", Unit: "次", PriceCents: 10000,
	}})
	res, err := svc.Create(context.Background(), QuoteInput{
		CountyID: "c1", SkuCode: "ESCORT_HALF", Quantity: 2, ScheduledStartAt: 1,
		IsNightEmergency: true, TransportFeeCents: 1500,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// base=20000, night=10000, transport=1500
	if res.TotalCents != 31500 || len(res.Lines) != 3 {
		t.Fatalf("unexpected quote: %+v", res)
	}
}

func TestQuoteServiceValidation(t *testing.T) {
	svc := NewQuoteService(fakePrices{})
	_, err := svc.Create(context.Background(), QuoteInput{CountyID: "", SkuCode: "A", ScheduledStartAt: 1})
	if ae, ok := errs.As(err); !ok || ae.Code != errs.CodeValidation {
		t.Fatalf("expected validation error, got %v", err)
	}
	svc = NewQuoteService(fakePrices{})
	_, err = svc.Create(context.Background(), QuoteInput{CountyID: "c1", SkuCode: "A", ScheduledStartAt: 1})
	if ae, ok := errs.As(err); !ok || ae.Code != errs.CodeNotFound {
		t.Fatalf("expected not found for missing price, got %v", err)
	}
}
