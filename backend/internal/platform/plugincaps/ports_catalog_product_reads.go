package plugincaps

import "context"

// ---------------------------------------------------------------------------
// catalog.product_reads
// ---------------------------------------------------------------------------

// CapCatalogProductReads is the catalog module's product reads for other
// suites that need exact catalog rules (company scope, deleted rows) rather
// than the generic entity lookups.
const CapCatalogProductReads = "catalog.product_reads"

// CatalogProductReadsPort is provided by the catalog module (owner of
// products). Methods run on the transaction carried by ctx, when there is one.
type CatalogProductReadsPort interface {
	// ProductInCompany reports whether the product exists, not deleted, in
	// the tenant's company.
	ProductInCompany(ctx context.Context, tenantID, companyID, productID string) (bool, error)
	// ProductInventoryClasses maps every requested product to the inventory
	// account stored on it in the company (products.inventory_account,
	// deleted products included), InventoryAccount when it is unset or the
	// product is not the company's.
	ProductInventoryClasses(ctx context.Context, tenantID, companyID string, productIDs []string) (map[string]string, error)
	// ProductIDsInScope lists the ids of the company's products (not deleted)
	// within scope. It fails with ErrUnsupportedRowScope for a scope SQL
	// cannot express.
	ProductIDsInScope(ctx context.Context, tenantID, companyID string, scope RowScope) ([]string, error)
	// ProductSupplyFacts returns, for each requested product that is the
	// company's and not deleted, what a replenishment plan needs to know
	// about buying it. A product that is missing has no entry.
	ProductSupplyFacts(ctx context.Context, tenantID, companyID string, productIDs []string) (map[string]ProductSupplyFacts, error)
}

// ProductSupplyFacts are a product's buying terms as the catalog holds them.
type ProductSupplyFacts struct {
	Name string
	SKU  string
	// SupplierID is the product's usual supplier; empty when none is set.
	SupplierID string
	// LeadTimeDays is how long an order takes to arrive; 0 when not set.
	LeadTimeDays int
	// ReorderQuantity is the smallest quantity worth ordering and
	// MaxStockLevel the most to hold; 0 when not set.
	ReorderQuantity float64
	MaxStockLevel   float64
	// ReorderLevel is the product's reorder level, else its minimum stock; 0
	// when neither is set.
	ReorderLevel float64
	// UnitCost is the product's cost price.
	UnitCost float64
}
