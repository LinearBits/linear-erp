package plugincaps

import (
	"context"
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
}

// ---------------------------------------------------------------------------
// memberships.lookup / tickets.lookup
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// logistics.receive
// ---------------------------------------------------------------------------
