package application

import "context"

// PriceQuote is the published price book entry for a county + SKU.
type PriceQuote struct {
	PriceBookID      string
	PriceBookVersion string
	SkuCode          string
	SkuName          string
	Category         string
	Unit             string
	PriceCents       int64
	RequiresCareAide bool
	Included         []string
	Excluded         []string
}

// PriceProvider is the catalog module's public interface consumed by other modules.
type PriceProvider interface {
	GetPublishedPrice(ctx context.Context, countyID, skuCode string) (*PriceQuote, error)
	SKURequiresCareAide(ctx context.Context, skuCode string) (bool, error)
}
