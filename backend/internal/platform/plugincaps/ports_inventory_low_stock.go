package plugincaps

import "context"

// ---------------------------------------------------------------------------
// inventory.low_stock
// ---------------------------------------------------------------------------

// CapInventoryLowStock is the inventory module's low-stock rule
// (productfields.LowStockItemsCTE) for other suites' figures.
const CapInventoryLowStock = "inventory.low_stock"

// LowStockQuery selects the sellable items of a company to check.
type LowStockQuery struct {
	TenantID, CompanyID string
	// SampleLimit caps the sample (10 when not positive).
	SampleLimit int
	// ProductIDs, when Restricted, limits the items to these products; an
	// empty list then matches nothing.
	ProductIDs []string
	Restricted bool
}

// InventoryLowStockPort is provided by the inventory module.
type InventoryLowStockPort interface {
	// LowStockCountAndSample counts the products with a sellable item (the
	// product itself, or one of its variants) at or below its reorder
	// threshold and returns the SampleLimit lowest, lowest stock first, as
	// rows with id, variant_id, name, variant_name, sku, stock_quantity and
	// threshold of the product's lowest item, and low_items, how many of its
	// items are low. warehouse_name is the warehouse the stock and threshold
	// are of, null when they are the whole company's.
	LowStockCountAndSample(ctx context.Context, q LowStockQuery) (int64, []map[string]any, error)
}
