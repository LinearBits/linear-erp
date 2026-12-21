package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// catalog.lookup
// ---------------------------------------------------------------------------

// ProductInfo represents essential product information for cross-module lookups.
type ProductInfo struct {
	ProductID string  `json:"product_id"`
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	BasePrice float64 `json:"base_price"`
	Unit      string  `json:"unit"`
	IsActive  bool    `json:"is_active"`
	Category  string  `json:"category,omitempty"`
}

// EntityListPage is a portable paginated entity list for cross-module bulk reads.
type EntityListPage struct {
	Items []map[string]any `json:"items"`
	Total int64            `json:"total"`
}

// CatalogProductsQuery scopes and paginates catalog product listings.
type CatalogProductsQuery struct {
	Search     string `json:"search,omitempty"`
	CategoryID string `json:"category_id,omitempty"`
	BrandID    string `json:"brand_id,omitempty"`
	Limit      int32  `json:"limit"`
	Offset     int32  `json:"offset"`
}

// CategoryInfo is a lightweight category record for cross-module lookups.
type CategoryInfo struct {
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
	IsActive   bool   `json:"is_active"`
}

// BrandInfo is a lightweight brand record for cross-module lookups.
type BrandInfo struct {
	BrandID  string `json:"brand_id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

// CatalogLookupPort is the product lookup capability provided by the catalog module.
// Other modules use this to query product information without importing catalog directly.
type CatalogLookupPort interface {
	// GetProduct returns product information by ID.
	GetProduct(ctx context.Context, productID string) (*ProductInfo, error)
	// GetProductBySKU returns product information by SKU.
	GetProductBySKU(ctx context.Context, sku string) (*ProductInfo, error)
	// ListProductsByCategory returns products in a category.
	ListProductsByCategory(ctx context.Context, categoryID string, limit int) ([]ProductInfo, error)
	// ListProducts returns scoped product records for POS/catalog bulk reads.
	ListProducts(ctx context.Context, query CatalogProductsQuery) (EntityListPage, error)
	// ListCategories returns category records scoped to the request tenant/company.
	ListCategories(ctx context.Context, limit int) ([]map[string]any, error)
	// ListBrands returns brand records scoped to the request tenant/company.
	ListBrands(ctx context.Context, limit int) ([]map[string]any, error)
	// ListVariants returns product variant records scoped to the request tenant/company.
	ListVariants(ctx context.Context, limit int) ([]map[string]any, error)
	// GetProductRecord returns the raw product row for modules needing full catalog fields.
	GetProductRecord(ctx context.Context, productID string) (map[string]any, error)
	// GetVariantRecord returns the raw variant row for modules needing full catalog fields.
	GetVariantRecord(ctx context.Context, variantID string) (map[string]any, error)
	// ListProductRecords returns scoped product rows with caller filters.
	ListProductRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	// ListVariantRecords returns scoped variant rows with caller filters.
	ListVariantRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// ProductSnapshot carries inventory-relevant product fields without importing catalog.
type ProductSnapshot struct {
	ProductID          string `json:"product_id"`
	Name               string `json:"name"`
	AllowNegativeStock bool   `json:"allow_negative_stock"`
	// TrackInventory is false for services and other non-stock items, which
	// hold no stock.
	TrackInventory bool `json:"track_inventory"`
	// HasVariants is set when the product has variants: it holds stock only
	// per variant.
	HasVariants bool `json:"has_variants"`
	Exists      bool `json:"exists"`
}

// VariantSnapshot carries inventory-relevant variant fields without importing catalog.
type VariantSnapshot struct {
	VariantID          string `json:"variant_id"`
	ProductID          string `json:"product_id"`
	Name               string `json:"name"`
	AllowNegativeStock bool   `json:"allow_negative_stock"`
	Exists             bool   `json:"exists"`
}

// CatalogSnapshots are product and variant snapshots by id. An id that names no
// row has a snapshot whose Exists is false.
type CatalogSnapshots struct {
	Products map[string]*ProductSnapshot
	Variants map[string]*VariantSnapshot
}

// CatalogProductSnapshotPort exposes product/variant snapshots for inventory modules.
type CatalogProductSnapshotPort interface {
	// GetSnapshots is GetProductSnapshot and GetVariantSnapshot for many ids.
	GetSnapshots(ctx context.Context, productIDs, variantIDs []string) (CatalogSnapshots, error)
	GetProductSnapshot(ctx context.Context, productID string) (*ProductSnapshot, error)
	GetVariantSnapshot(ctx context.Context, variantID string) (*VariantSnapshot, error)
	ProductExists(ctx context.Context, productID string) (bool, error)
}
