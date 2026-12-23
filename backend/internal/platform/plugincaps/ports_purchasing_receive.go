package plugincaps

import "context"

const CapPurchasingReceive = "purchasing.receive"

// PurchaseOrderReceiptHead is the locked purchase order a receipt posts against.
type PurchaseOrderReceiptHead struct {
	ID, Status, Currency, SupplierID, SupplierName, OrderNumber string
	// PaymentTerms are the order's ("net_30"), which its supplier bills take.
	PaymentTerms string
	// WarehouseID is the warehouse the order is for, when it names one.
	WarehouseID string
}

// PurchaseOrderReceiptLine is a locked purchase-order line; UnitCost is net
// per ordered unit in the order's currency. BillUnitPrice also carries the
// included tax when the approved order used tax-inclusive supplier prices.
type PurchaseOrderReceiptLine struct {
	ID, ProductID, VariantID, Description string
	Ordered, Received, UnitCost           float64
	BillUnitPrice                         float64
	// Unit and UnitsPerPack are the pack the line was ordered in, empty and 0
	// when it was ordered by the unit.
	Unit         string
	UnitsPerPack float64
}

// PurchasingReceivePort locks a purchase order and applies received quantities.
type PurchasingReceivePort interface {
	LockPurchaseOrder(ctx context.Context, tenantID, companyID, purchaseOrderID string) (PurchaseOrderReceiptHead, []PurchaseOrderReceiptLine, error)
	// ApplyPurchaseOrderReceipt adds received quantities to the order's lines; a
	// line may end up to overReceiptPct percent above its ordered quantity
	// (the company's over-receipt allowance, 0 for none).
	ApplyPurchaseOrderReceipt(ctx context.Context, tenantID, companyID, purchaseOrderID string, received map[string]float64, overReceiptPct float64) (string, error)
	// ReturnPurchaseOrderReceipt takes returned quantities back off the
	// order's lines, so the order expects them again; a line cannot go below
	// nothing received. It returns the order's status after it.
	ReturnPurchaseOrderReceipt(ctx context.Context, tenantID, companyID, purchaseOrderID string, returned map[string]float64) (string, error)
}
