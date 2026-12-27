package plugincaps

import "context"

// CapCatalogStockFacts gives the supply suite the product facts its stock
// rules and reports read, without querying the catalog tables.
const CapCatalogStockFacts = "catalog.stock_facts"

// ProductLabel names a product in a report.
type ProductLabel struct {
	Name     string
	SKU      string
	Category string
}

// ProductCensus counts a company's live (not deleted, not archived) products
// and lists the ones that track inventory.
type ProductCensus struct {
	Total      int64
	TrackedIDs []string
}

// StockedItem is a sellable stock item: an active variant, or a product
// without active variants (VariantID ""), of a live, active product that
// tracks inventory. Threshold is its own reorder level as exact decimal text:
// the variant's reorder or minimum stock level, then its product's; "0" when
// it has none (inventory then uses the company's low-stock level). The json
// names are the ones inventory's low-stock rule reads the items by.
type StockedItem struct {
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id"`
	Name        string `json:"name"`
	VariantName string `json:"variant_name"`
	SKU         string `json:"sku"`
	Threshold   string `json:"threshold"`
	// What inventory's reorder rule is told besides (0: not set). A variant's
	// own reorder quantity and cost come before its product's.
	ReorderQuantity float64 `json:"-"`
	MaxStockLevel   float64 `json:"-"`
	UnitCost        float64 `json:"-"`
	LeadTimeDays    int     `json:"-"`
}

// CatalogStockFactsPort is provided by catalog. Each call runs in the
// transaction ctx carries, if any.
type CatalogStockFactsPort interface {
	// ProductTracking returns the serial and batch flags of the keys whose
	// product exists in the company (a variant's own flags add to its
	// product's). A key whose product does not exist is left out.
	ProductTracking(ctx context.Context, tenantID, companyID string, keys []TrackingKey) (map[TrackingKey]TrackingFlags, error)
	// StyleWithVariants returns the name of one of productIDs that has live,
	// active variants (sizes or colours), or found=false when none has.
	StyleWithVariants(ctx context.Context, tenantID string, productIDs []string) (name string, found bool, err error)
	// ProductCensus counts the company's live products.
	ProductCensus(ctx context.Context, tenantID, companyID string) (ProductCensus, error)
	// ProductLabels returns the name, SKU and category name of the tenant's
	// products among productIDs; a product that does not exist is left out.
	ProductLabels(ctx context.Context, tenantID string, productIDs []string) (map[string]ProductLabel, error)
	// StockedItems lists the company's sellable stock items with their own
	// reorder thresholds.
	StockedItems(ctx context.Context, tenantID, companyID string) ([]StockedItem, error)
	// ProductParts returns what the products are made of: every bundle, and
	// every other product with a list of parts. A product that is neither, or
	// does not exist in the company, is left out.
	ProductParts(ctx context.Context, tenantID, companyID string, productIDs []string) (ProductPartLists, error)
	// MadeAheadItems lists the company's products kept in stock that have a
	// list of parts, one per variant for a product with variants, whose name
	// contains search. It returns at most limit of them, by name.
	MadeAheadItems(ctx context.Context, tenantID, companyID, search string, limit int) ([]MadeAheadItem, error)
}
