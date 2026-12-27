package types

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type BaseModel = store.BaseModel
type Pagination = store.Pagination
type ListResult[T any] = store.ListResult[T]
type EntityRevision = crud.EntityRevision

type Category struct {
	BaseModel
	ParentID    string   `json:"parent_id"   db:"parent_id"`
	Code        string   `json:"code"        db:"code"`
	Name        string   `json:"name"        db:"name"`
	Description string   `json:"description" db:"description"`
	Tags        []string `json:"tags"        db:"tags"`
	IsActive    bool     `json:"is_active"   db:"is_active"`
}

// ProductVariant is a product_variants row.
type ProductVariant = catalogrow.ProductVariant

// BulkUpdateResponse describes the result of a bulk update operation.
type BulkUpdateResponse struct {
	Success bool     `json:"success"`
	Updated int      `json:"updated"`
	Total   int      `json:"total"`
	Errors  []string `json:"errors,omitempty"`
}

// ProductHistoryResponse describes the edit history of a product.
type ProductHistoryResponse struct {
	Items []ProductEditHistory `json:"items"`
	Total int                  `json:"total"`
}

// DuplicateVariantResponse describes the result of duplicating a variant.
type DuplicateVariantResponse struct {
	Variant        *ProductVariant `json:"variant"`
	DuplicatedFrom string          `json:"duplicated_from"`
}

// ImportResultResponse describes the result of an import operation.
type ImportResultResponse struct {
	Created  int `json:"created,omitempty"`
	Updated  int `json:"updated,omitempty"`
	Imported int `json:"imported,omitempty"`
	Fixed    int `json:"fixed,omitempty"`
	Total    int `json:"total"`
}

// BarcodeValidationResponse describes the result of barcode uniqueness validation.
type BarcodeValidationResponse struct {
	Valid      bool               `json:"valid"`
	Duplicates []BarcodeDuplicate `json:"duplicates"`
}

// BarcodeDuplicate describes a single barcode collision.
type BarcodeDuplicate struct {
	Code        string `json:"code"`
	EntityType  string `json:"entity_type"`
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id"`
	ProductName string `json:"product_name"`
	SKU         string `json:"sku"`
}

// BulkProductUpdateRow describes a single row in a bulk update operation.
type BulkProductUpdateRow struct {
	ID   string         `json:"id"`
	Data map[string]any `json:"data"`
}

// BulkUpdateProductsRequest applies one patch to several products.
type BulkUpdateProductsRequest struct {
	IDs     []string       `json:"ids"`
	Updates map[string]any `json:"updates"`
}

// ParseRows expands the request into one bulk-update row per product.
func (r BulkUpdateProductsRequest) ParseRows() ([]BulkProductUpdateRow, error) {
	if len(r.IDs) == 0 || len(r.Updates) == 0 {
		return nil, apperr.Validation("ids and updates are required")
	}
	rows := make([]BulkProductUpdateRow, 0, len(r.IDs))
	for _, id := range r.IDs {
		rows = append(rows, BulkProductUpdateRow{ID: id, Data: maps.CloneAny(r.Updates)})
	}
	return rows, nil
}

// LookupBarcodeRequest resolves a scanned code across catalog entities in one round trip.
type LookupBarcodeRequest struct {
	Barcode   string `json:"barcode"`
	CompanyID string `json:"company_id"`
	// FirstMatch stops at the first kind of record that has the code: product
	// or variant, then serial number, customer, gift card, coupon and employee.
	// The till acts on one match in that order, so the rest are read for nothing.
	FirstMatch bool `json:"first_match"`
}

// BarcodeLookupMatch is one entity hit for a scanned code.
type BarcodeLookupMatch struct {
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	Label       string `json:"label"`
	Sublabel    string `json:"sublabel,omitempty"`
	SourceField string `json:"sourceField,omitempty"`
	// ProductID and VariantID are what a variant or a serial number belongs to.
	ProductID string `json:"product_id,omitempty"`
	VariantID string `json:"variant_id,omitempty"`
	// PackName and PackUnits are set when the code is a pack's: one scan is
	// that many of the item's own unit.
	PackName  string  `json:"pack_name,omitempty"`
	PackUnits float64 `json:"pack_units,omitempty"`
}

// LookupBarcodeResponse is returned by the lookupBarcode function.
type LookupBarcodeResponse struct {
	Matches []BarcodeLookupMatch `json:"matches"`
	Product map[string]any       `json:"product,omitempty"`
	Variant map[string]any       `json:"variant,omitempty"`
}

// BarcodeValidationRequest describes a request to validate barcodes.
type BarcodeValidationRequest struct {
	Codes            []string `json:"codes"`
	Barcodes         []string `json:"barcodes"`
	CompanyID        string   `json:"company_id"`
	ExcludeProductID string   `json:"currentProductId"`
	ExcludeVariantID string   `json:"currentVariantId"`
}

// VariantImportItem is one imported variant. Its product is named by id
// (import into one product) or by exact name within the company (a
// multi-product sheet).
type VariantImportItem struct {
	ProductID   string            `json:"product_id,omitempty"`
	ProductName string            `json:"product_name,omitempty"`
	Name        string            `json:"name"`
	SKU         string            `json:"sku,omitempty"`
	Barcode     string            `json:"barcode,omitempty"`
	ScaleNumber *float64          `json:"scale_number,omitempty"`
	Price       float64           `json:"price"`
	CostPrice   float64           `json:"cost_price"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// VariantImportResult reports an import: each product's variants are created
// together or not at all.
type VariantImportResult struct {
	Created          int      `json:"created"`
	Skipped          int      `json:"skipped"`
	SkippedRows      []int    `json:"skipped_rows,omitempty"` // One-based data rows, excluding the CSV header.
	Total            int      `json:"total"`
	Errors           []string `json:"errors,omitempty"`
	NotFoundProducts []string `json:"not_found_products,omitempty"`
}

// ProductImportItem is one row in a bulk product upload (CSV/XLSX/API).
type ProductImportItem struct {
	Name            string             `json:"name"`
	SKU             string             `json:"sku,omitempty"`
	Barcode         string             `json:"barcode,omitempty"`
	Description     string             `json:"description,omitempty"`
	CategoryID      string             `json:"category_id,omitempty"`
	CategoryName    string             `json:"category_name,omitempty"`
	Price           *float64           `json:"price,omitempty"`
	CostPrice       *float64           `json:"cost_price,omitempty"`
	UnitOfMeasure   string             `json:"unit_of_measure,omitempty"`
	ProductType     string             `json:"product_type,omitempty"`
	TrackInventory  *bool              `json:"track_inventory,omitempty"`
	AvailableInPOS  *bool              `json:"available_in_pos,omitempty"`
	ReorderLevel    *float64           `json:"reorder_level,omitempty"`
	ImageURL        string             `json:"image_url,omitempty"`
	IsActive        *bool              `json:"is_active,omitempty"`
	InitialStock    *float64           `json:"initial_stock,omitempty"`
	WarehouseID     string             `json:"warehouse_id,omitempty"`
	WarehouseName   string             `json:"warehouse_name,omitempty"`
	StockByLocation map[string]float64 `json:"stock_by_location,omitempty"`
	SupplierID      string             `json:"supplier_id,omitempty"`
	// SupplierName is the supplier's name or code.
	SupplierName       string   `json:"supplier_name,omitempty"`
	LeadTimeDays       *float64 `json:"lead_time_days,omitempty"`
	ReorderQuantity    *float64 `json:"reorder_quantity,omitempty"`
	MaxStockLevel      *float64 `json:"max_stock_level,omitempty"`
	TrackSerialNumbers *bool    `json:"track_serial_numbers,omitempty"`
	TrackBatches       *bool    `json:"track_batches,omitempty"`
	AllowNegativeStock *bool    `json:"allow_negative_stock,omitempty"`
	// ItemCode is the product's code in the public list ItemCodeList names.
	ItemCode     string `json:"item_code,omitempty"`
	ItemCodeList string `json:"item_code_list,omitempty"`
	// TaxCategory picks the tax rates of the product; TaxRate, in percent, is
	// charged in their place.
	TaxCategory string   `json:"tax_category,omitempty"`
	TaxRate     *float64 `json:"tax_rate,omitempty"`
	// CustomFields are the values of the company's own product fields, by key.
	CustomFields map[string]any `json:"custom_fields,omitempty"`
}

// ImportProductsRequest uploads products in bulk with optional SKU upsert,
// category auto-creation, per-location opening stock, and dry-run validation.
type ImportProductsRequest struct {
	CompanyID          string              `json:"company_id,omitempty"`
	Mode               string              `json:"mode,omitempty"` // "upsert" (default) or "create_only"
	DryRun             bool                `json:"dry_run,omitempty"`
	DefaultWarehouseID string              `json:"default_warehouse_id,omitempty"`
	Products           []ProductImportItem `json:"products"`
}

// ProductImportRowOutcome reports the disposition of one uploaded product row.
type ProductImportRowOutcome struct {
	Row             int     `json:"row"` // 1-based row index in Products
	SKU             string  `json:"sku,omitempty"`
	Name            string  `json:"name,omitempty"`
	Action          string  `json:"action"` // "create", "update", "skip", "error"
	ProductID       string  `json:"product_id,omitempty"`
	CategoryCreated string  `json:"category_created,omitempty"`
	StockSeeded     float64 `json:"stock_seeded,omitempty"`
	Note            string  `json:"note,omitempty"`
	Error           string  `json:"error,omitempty"`
}

// ProductImportResult summarizes a bulk product upload or dry-run preview.
type ProductImportResult struct {
	DryRun            bool                      `json:"dry_run"`
	Total             int                       `json:"total"`
	Created           int                       `json:"created"`
	Updated           int                       `json:"updated"`
	Skipped           int                       `json:"skipped"`
	Failed            int                       `json:"failed"`
	CategoriesCreated []string                  `json:"categories_created,omitempty"`
	StockLinesPosted  int                       `json:"stock_lines_posted,omitempty"`
	Rows              []ProductImportRowOutcome `json:"rows"`
}

type ListProductsFilters struct {
	TenantID   string
	CompanyID  string
	CategoryID string
	IsActive   *bool
	Page       int
	Size       int
}

type ProductNavigationRequest struct {
	ProductID string `json:"product_id"`
}

type ProductNavigationResponse struct {
	PreviousID string `json:"previous_id,omitempty"`
	NextID     string `json:"next_id,omitempty"`
	Position   int64  `json:"position"`
	Total      int64  `json:"total"`
}

type ProductQuickStats struct {
	// BranchesOnly: the stock is that of the caller's branches, and what was
	// sold or ordered, which is not kept by branch, is left out.
	BranchesOnly   bool    `json:"branches_only,omitempty"`
	Unit           string  `json:"unit"`
	TotalStock     float64 `json:"stockQty"`
	TotalReserved  float64 `json:"total_reserved"`
	ForecastedQty  float64 `json:"forecastedQty"`
	InCount        int     `json:"inCount"`
	OutCount       int     `json:"outCount"`
	SoldQty        float64 `json:"soldQty"`
	SoldOrderCount int     `json:"soldOrderCount"`
	DocumentsCount int64   `json:"documentsCount"`
	PurchaseOrders int64   `json:"purchaseOrderCount"`
	SerialCount    int64   `json:"serialCount"`
	MinStock       float64 `json:"minStock"`
	MaxStock       float64 `json:"maxStock"`
}

// ProductEditHistory is one entry of a product's (or variant's) edit history,
// read from its entity revisions.
type ProductEditHistory struct {
	store.BaseModel
	ProductID      string          `json:"product_id"`
	VariantID      string          `json:"variant_id"`
	EntityType     string          `json:"entity_type"`
	EditReason     string          `json:"edit_reason"`
	PreviousData   json.RawMessage `json:"previous_data"`
	NewData        json.RawMessage `json:"new_data"`
	RollbackFromID string          `json:"rollback_from_id"`
	IsRollback     bool            `json:"is_rollback"`
	EditedBy       string          `json:"edited_by"`
	ChangedFields  []string        `json:"changed_fields"`
}
