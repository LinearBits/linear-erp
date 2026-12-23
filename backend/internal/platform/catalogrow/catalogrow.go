// Package catalogrow holds the catalog's product and variant rows in the
// shape the catalog tables store them, for the modules that read products
// (sales, POS) without importing the catalog module, and the package tiers
// those rows price by.
package catalogrow

import (
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// ProductTracksStock reports whether a catalog row can generate stock movements.
func ProductTracksStock(product map[string]any) bool {
	if tracked := product["track_inventory"]; tracked != nil && !conv.ToBool(tracked) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(conv.AsString(product["product_type"]))) {
	case "service", "non_inventory", "non-inventory", "digital", "bundle":
		return false
	default:
		return true
	}
}

// IsBundle reports whether a product is made of its parts as it is sold: it
// keeps no stock of its own, but its parts do.
func IsBundle(product map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(conv.AsString(product["product_type"])), "bundle")
}

// DefaultMinimumAge is the buyer's age for a restricted product that names none.
const DefaultMinimumAge = 18

// RequiredAge is the age a buyer of the product must have, 0 for anyone.
func (p *Product) RequiredAge() int {
	switch {
	case !p.RequiresAgeVerification:
		return 0
	case p.MinAge > 0:
		return p.MinAge
	default:
		return DefaultMinimumAge
	}
}

// Product is a products row.
type Product struct {
	store.BaseModel
	Name             string   `json:"name"                 db:"name"`
	SKU              string   `json:"sku"                  db:"sku"`
	Barcode          string   `json:"barcode"              db:"barcode"`
	ProductType      string   `json:"product_type"         db:"product_type"`
	CategoryID       string   `json:"category_id"          db:"category_id"`
	CategoryIDs      []string `json:"category_ids"         db:"category_ids"`
	BrandID          string   `json:"brand_id"             db:"brand_id"`
	SupplierID       string   `json:"supplier_id"          db:"supplier_id"`
	Description      string   `json:"description"          db:"description"`
	ShortDescription string   `json:"short_description"    db:"short_description"`
	Price            float64  `json:"price"                db:"price"`
	// MinPrice is the lowest net unit price a sale may take the product to
	// without a manager's approval (0: no floor).
	MinPrice  float64  `json:"min_price"            db:"min_price"`
	CostPrice float64  `json:"cost_price"           db:"cost_price"`
	MSRP      float64  `json:"msrp"                 db:"msrp"`
	TaxRate   *float64 `json:"tax_rate"             db:"tax_rate"`
	// TaxCategory picks the company tax rule ("exempt" sells tax free).
	TaxCategory string `json:"tax_category"         db:"tax_category"`
	// RequiresAgeVerification sells the product only to a buyer whose age was
	// checked to be at least MinAge (RequiredAge).
	RequiresAgeVerification bool            `json:"requires_age_verification" db:"requires_age_verification"`
	MinAge                  int             `json:"min_age" db:"min_age"`
	MinStockLevel           float64         `json:"min_stock_level"      db:"min_stock_level"`
	MaxStockLevel           float64         `json:"max_stock_level"      db:"max_stock_level"`
	UnitOfMeasure           string          `json:"unit_of_measure"      db:"unit_of_measure"`
	TrackInventory          bool            `json:"track_inventory"      db:"track_inventory"`
	TrackBatches            bool            `json:"track_batches"        db:"track_batches"`
	Tags                    []string        `json:"tags"                 db:"tags"`
	Barcodes                []string        `json:"barcodes"             db:"barcodes"`
	Images                  []string        `json:"images"               db:"images"`
	ImageURL                string          `json:"image_url"            db:"image_url"`
	Packaging               json.RawMessage `json:"packaging"            db:"packaging"`
	Attributes              json.RawMessage `json:"attributes"           db:"attributes"`
	Dimensions              json.RawMessage `json:"dimensions"           db:"dimensions"`
	AllowNegativeStock      bool            `json:"allow_negative_stock" db:"allow_negative_stock"`
	IsActive                bool            `json:"is_active"            db:"is_active"`
	// InventoryAccount is the inventory account the product is carried in
	// (plugincaps.InventoryAccount / RawMaterials / FinishedGoods); fixed once
	// the product has stock movements.
	InventoryAccount string `json:"inventory_account,omitempty" db:"inventory_account"`
}

// ProductVariant is a product_variants row.
type ProductVariant struct {
	store.BaseModel
	ProductID       string  `json:"product_id"                  db:"product_id"`
	Name            string  `json:"name"                        db:"name"`
	SKU             string  `json:"sku"                         db:"sku"`
	Barcode         string  `json:"barcode"                     db:"barcode"`
	SupplierSKU     string  `json:"supplier_sku"                db:"supplier_sku"`
	Price           float64 `json:"price"                       db:"price"`
	CostPrice       float64 `json:"cost_price"                  db:"cost_price"`
	PricingMode     string  `json:"pricing_mode,omitempty"      db:"pricing_mode"`
	PriceExtra      float64 `json:"price_extra,omitempty"       db:"price_extra"`
	CostPricingMode string  `json:"cost_pricing_mode,omitempty" db:"cost_pricing_mode"`
	CostExtra       float64 `json:"cost_extra,omitempty"        db:"cost_extra"`
	// TaxRate / TaxCategory, when set, replace the product's tax settings.
	TaxRate       *float64        `json:"tax_rate,omitempty"          db:"tax_rate"`
	TaxCategory   string          `json:"tax_category,omitempty"      db:"tax_category"`
	MinStockLevel float64         `json:"min_stock_level"             db:"min_stock_level"`
	Packaging     json.RawMessage `json:"packaging"                   db:"packaging"`
	// AdditionalPackages is the variant's own package list (only variants
	// have the column; a product keeps its list in packaging).
	AdditionalPackages json.RawMessage `json:"additional_packages" db:"additional_packages"`
	Attributes         json.RawMessage `json:"attributes"                  db:"attributes"`
	Dimensions         json.RawMessage `json:"dimensions"                  db:"dimensions"`
	IsActive           bool            `json:"is_active"                   db:"is_active"`
	AllowZeroStock     bool            `json:"allow_zero_stock"            db:"allow_zero_stock"`
	// AllowNegativeStock lets this variant sell past zero even when its
	// product does not.
	AllowNegativeStock bool     `json:"allow_negative_stock" db:"allow_negative_stock"`
	Tags               []string `json:"tags"                 db:"tags"`
}
