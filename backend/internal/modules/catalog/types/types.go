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
}

// BarcodeLookupMatch is one entity hit for a scanned code.
type BarcodeLookupMatch struct {
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	Label       string `json:"label"`
	Sublabel    string `json:"sublabel,omitempty"`
	SourceField string `json:"sourceField,omitempty"`
	ProductID   string `json:"product_id,omitempty"`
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
