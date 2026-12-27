package plugincaps

import (
	"context"
	"encoding/json"

	"github.com/shopspring/decimal"
)

// SalesLoyaltyPort is the customer loyalty resolution capability provided by the sales module.
// Other modules (like workflow) use this to resolve customer loyalty context.
type SalesLoyaltyPort interface {
	ResolveLoyaltyContext(ctx context.Context, input map[string]any) (map[string]any, error)
}

// ---------------------------------------------------------------------------
// sales.pricing
// ---------------------------------------------------------------------------

// SalesPricingPort is the pricing engine capability provided by the sales module.
// Other modules (like workflow) use this to resolve pricing without importing the sales module directly.
type SalesPricingPort interface {
	GetProductBase(ctx context.Context, productID string) (basePrice float64, product map[string]any, cost float64, err error)
	ResolveVariantCatalogPrice(ctx context.Context, product map[string]any, variantID string) (float64, error)
	ApplyPriceList(ctx context.Context, productID, customerID, customerGroupID string, basePrice float64) (listPrice float64, priceSource string, found bool, err error)
	ApplyPriceListWithContext(ctx context.Context, pricingCtx map[string]any, basePrice float64) (listPrice float64, priceSource string, found bool, err error)
	ApplyQuantityBreak(ctx context.Context, productID string, quantity, currentPrice float64) (finalPrice float64, applied bool, err error)
	// ApplyCustomerDiscount takes what the customer always gets off a unit
	// price: the trade tier's percentage, else the membership's, else the
	// customer group's. source names which one it was.
	ApplyCustomerDiscount(ctx context.Context, pricingCtx map[string]any, currentPrice float64) (finalPrice float64, source string, applied bool, err error)
}

// ---------------------------------------------------------------------------
// sales.promotions
// ---------------------------------------------------------------------------

// SalesPromotionsPort is the promotion engine capability provided by the sales module.
// Other modules (like workflow) use this to match/apply promotions without importing the sales module directly.
type SalesPromotionsPort interface {
	MatchCartPromotions(ctx context.Context, input map[string]any) (map[string]any, error)
	ApplyPromotions(ctx context.Context, req ApplyPromotionsRequest) (*ApplyPromotionsResponse, error)
	// POS init bulk reads for pricing/promotion entities.
	ListPriceLists(ctx context.Context, limit int) ([]map[string]any, error)
	ListPromotions(ctx context.Context, limit int) ([]map[string]any, error)
	ListCoupons(ctx context.Context, limit int) ([]map[string]any, error)
}

// SaleItemInfo is a lightweight sale line for cross-module inventory valuation.
type SaleItemInfo struct {
	ProductID string          `json:"product_id"`
	Quantity  float64         `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
}

// SalesLookupPort exposes sales-owned read models without importing the sales module.
type SalesLookupPort interface {
	GetSaleWithItems(ctx context.Context, tenantID, companyID, saleID string) ([]SaleItemInfo, error)
	GetSale(ctx context.Context, tenantID, companyID, saleID string) (map[string]any, error)
	ListSales(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	ListReturns(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	// ProductSoldQuantity is what the company sold of the product on the sales
	// that count (completed, partially refunded, refunded) less what customers
	// returned, and the number of those sales.
	ProductSoldQuantity(ctx context.Context, tenantID, companyID, productID string) (quantity float64, sales int64, err error)
}

// ---------------------------------------------------------------------------
// sales.checkout
// ---------------------------------------------------------------------------

// SalesCheckoutPort is the sale checkout capability behind the
// processSaleTransaction, processVoidTransaction and settleCustomerDue
// functions. Each method takes the function's JSON payload, which the sales
// module decodes into its own request type (one schema, no copy to drift).
type SalesCheckoutPort interface {
	ProcessSaleTransaction(ctx context.Context, payload json.RawMessage) (any, error)
	VoidSale(ctx context.Context, payload json.RawMessage) (any, error)
	SettleCustomerDue(ctx context.Context, payload json.RawMessage) (any, error)
}

// ---------------------------------------------------------------------------
// pos.session_ops
// ---------------------------------------------------------------------------
