package plugincaps

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// PurchaseReceiveLine is one received line of a goods receipt (stock at a unit cost).
type PurchaseReceiveLine struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	WarehouseID string  `json:"warehouse_id"`
	Quantity    float64 `json:"quantity"`
	UnitCost    float64 `json:"unit_cost,omitempty"`
	// SerialNumbers are the serials the line brings in, for its stock movement.
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	// Batches are the batch units the line brings in, for its stock movement.
	Batches []StockBatch `json:"batches,omitempty"`
}

// PurchaseOrderMatchInfo is the procurement document slice used by finance three-way match.
type PurchaseOrderMatchInfo struct {
	PurchaseOrderID string  `json:"purchase_order_id"`
	Total           float64 `json:"total"`
	SupplierID      string  `json:"supplier_id"`
}

// GoodsReceiptMatchInfo is the goods receipt slice used by finance three-way match.
type GoodsReceiptMatchInfo struct {
	ReceiptID     string  `json:"receipt_id"`
	InvoiceAmount float64 `json:"invoice_amount"`
}

// PurchasingLookupPort exposes purchase order and goods receipt reads for finance reconciliation.
type PurchasingLookupPort interface {
	GetPurchaseOrder(ctx context.Context, purchaseOrderID string) (*PurchaseOrderMatchInfo, error)
	GetGoodsReceipt(ctx context.Context, receiptID string) (*GoodsReceiptMatchInfo, error)
	GetPurchaseOrderRecord(ctx context.Context, purchaseOrderID string) (map[string]any, error)
	ListPurchaseOrders(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	GetGoodsReceiptRecord(ctx context.Context, receiptID string) (map[string]any, error)
}

// ---------------------------------------------------------------------------
// vendors.lookup
// ---------------------------------------------------------------------------

// How a supplier charges tax (vendors.tax_treatment). A supplier that is
// exempt or not registered for tax charges none, so its bills claim no input
// tax.
const (
	VendorTaxStandard      = "standard"
	VendorTaxExempt        = "exempt"
	VendorTaxNotRegistered = "not_registered"
)

// VendorChargesTax reports whether bills from a supplier with this
// tax_treatment carry tax. A record without one is standard.
func VendorChargesTax(treatment string) bool {
	return treatment != VendorTaxExempt && treatment != VendorTaxNotRegistered
}

// VendorInfo is essential vendor data for procurement workflows.
type VendorInfo struct {
	VendorID string `json:"vendor_id"`
	Name     string `json:"name"`
	Email    string `json:"email,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Status   string `json:"status"`
	Active   bool   `json:"active"`
}

// VendorLookupPort resolves vendor master data without importing the vendors
// module. A document's supplier_id is a vendors.id.
type VendorLookupPort interface {
	GetVendor(ctx context.Context, vendorID string) (*VendorInfo, error)
	// SupplierPrices answers each query with the price on the supplier's list
	// (VendorItem) that applies, or nil when the list has none.
	SupplierPrices(ctx context.Context, queries []SupplierPriceQuery) ([]*SupplierPrice, error)
}

// SupplierPriceQuery asks what a supplier charges for a quantity of an item,
// in one currency, on a day (YYYY-MM-DD).
type SupplierPriceQuery struct {
	VendorID, ProductID, VariantID string
	// Quantity is in the product's own unit; Unit is the pack it is ordered
	// in, empty when it is ordered by the unit.
	Quantity      float64
	Unit          string
	Currency, Day string
}

// SupplierPrice is a price on a supplier's list. UnitPrice is for one of the
// product's own unit, to four decimals. When the list prices a pack, Unit,
// UnitsPerPack and PackPrice are the pack and its price as listed.
type SupplierPrice struct {
	ID           string  `json:"id"`
	SupplierSKU  string  `json:"supplier_sku,omitempty"`
	UnitPrice    float64 `json:"unit_price"`
	Unit         string  `json:"unit_of_measure,omitempty"`
	UnitsPerPack float64 `json:"units_per_pack,omitempty"`
	PackPrice    float64 `json:"pack_price,omitempty"`
	Currency     string  `json:"currency"`
	// MinQuantity is the quantity the price starts at, in the unit it is for.
	MinQuantity  float64 `json:"min_quantity"`
	LeadTimeDays int     `json:"lead_time_days,omitempty"`
	ValidTo      string  `json:"valid_to,omitempty"`
}

// PriceOf is the price of a pack of size units: the listed one for a pack of
// that size, else that many units at the listed price.
func (p SupplierPrice) PriceOf(size float64) float64 {
	switch {
	case p.UnitsPerPack == size && size > 0:
		return p.PackPrice
	case p.UnitsPerPack > 0:
		return money.Round(p.PackPrice/p.UnitsPerPack*size, money.MaxDecimals)
	default:
		return money.Round(p.UnitPrice*size, money.MaxDecimals)
	}
}

// ---------------------------------------------------------------------------
// memberships.lookup / tickets.lookup
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// logistics.receive
// ---------------------------------------------------------------------------
