package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// PluginSpec returns the receiving entityplugin registration spec. Receiving
// posts every goods receipt (against a purchase order, or a quick receipt
// from a supplier), so it is on for every company.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "receiving",
		Title:            "Receiving & Putaway",
		Description:      "Goods receipts against purchase orders and putaway into warehouse stock",
		CatalogStatus:    "production",
		EnabledByDefault: true,
		Requires: []pluginkit.Capability{
			plugincaps.CapAuthorization,
			plugincaps.CapInventoryStock,
			plugincaps.CapPurchasingReceive,
			plugincaps.CapInventoryTracking,
		},
		Uses: []pluginkit.Capability{
			plugincaps.CapFinancePost,
			// The bill of a posted receipt; a quick receipt's register warehouse.
			plugincaps.CapFinanceDocuments,
			plugincaps.CapPOSRegisters,
		},
		Functions: []string{"receivePurchaseOrder", "quickReceive", "returnToSupplier", "billPurchaseOrder"},
	}
}

// ReceivePurchaseOrderLine is one received line of a purchase order: its
// purchase order line (po_line_id), or else its product (and variant), which
// takes the first line of that product with quantity still open.
type ReceivePurchaseOrderLine struct {
	PurchaseOrderLineID string `json:"po_line_id,omitempty"`
	ProductID           string `json:"product_id,omitempty"`
	VariantID           string `json:"variant_id,omitempty"`
	// Quantity is in the product's own unit; a line in packs may leave it out.
	Quantity float64 `json:"quantity"`
	InPacks
	Tracking
}

// InPacks is a received quantity entered in packs: PackQuantity of
// UnitOfMeasure, each holding UnitsPerPack of the product's own unit (the
// order line's pack, else the product's, when it is left out).
type InPacks struct {
	UnitOfMeasure string  `json:"unit_of_measure,omitempty"`
	UnitsPerPack  float64 `json:"units_per_pack,omitempty"`
	PackQuantity  float64 `json:"pack_quantity,omitempty"`
}

// Tracking is what a line of a serial- or batch-tracked product records:
// one serial number per unit (serial-tracked), or the batch the units belong
// to (batch-tracked). Untracked products send neither.
type Tracking struct {
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	BatchNumber   string   `json:"batch_number,omitempty"`
	// ExpiryDate is the batch's expiry (YYYY-MM-DD), optional.
	ExpiryDate string `json:"expiry_date,omitempty"`
}

// ReceivePurchaseOrderRequest receives goods against an approved (or sent,
// or partially received) purchase order into a chosen warehouse: one goods
// receipt, the stock at the order's net line costs, the receipt journal
// (Dr inventory / Cr goods received not invoiced) and a draft supplier bill
// for accounts payable, in one transaction.
type ReceivePurchaseOrderRequest struct {
	PurchaseOrderID string `json:"purchase_order_id"`
	// ReceiptID is the client's id for this receipt; a retry with the same id
	// receives nothing twice.
	ReceiptID   string `json:"receipt_id"`
	WarehouseID string `json:"warehouse_id"`
	// ReceivedDate is the receipt date (YYYY-MM-DD); today when empty.
	ReceivedDate string                     `json:"received_date,omitempty"`
	Notes        string                     `json:"notes,omitempty"`
	Lines        []ReceivePurchaseOrderLine `json:"lines"`
}

// ReceivePurchaseOrderResult names the goods receipt, its draft supplier bill
// (numbered by finance when it is issued) and the order's status after it.
type ReceivePurchaseOrderResult struct {
	ReceiptID           string `json:"receipt_id"`
	ReceiptNumber       string `json:"receipt_number"`
	BillID              string `json:"bill_id"`
	PurchaseOrderID     string `json:"purchase_order_id"`
	PurchaseOrderStatus string `json:"purchase_order_status"`
	// Total is the received value in the order's currency.
	Total float64 `json:"total"`
	// AlreadyReceived is true for a retry of a receipt already posted.
	AlreadyReceived bool     `json:"already_received,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}

// QuickReceiveLine is one product received without a purchase order.
type QuickReceiveLine struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	ProductName string  `json:"product_name,omitempty"`
	Quantity    float64 `json:"quantity"`
	// UnitCost is the supplier's price per unit in the company base currency.
	UnitCost float64 `json:"unit_cost"`
	InPacks
	// PackCost is the supplier's price of one pack, for a line in packs.
	PackCost float64 `json:"pack_cost,omitempty"`
	Tracking
}

// QuickReceiveRequest receives goods from a supplier without a purchase
// order (the POS/inventory quick receive): one goods receipt, the stock at the
// line costs, and a draft supplier bill for accounts payable.
type QuickReceiveRequest struct {
	// ReceiptID is the client's id for this receipt; a retry with the same id
	// receives nothing twice.
	ReceiptID   string `json:"receipt_id"`
	SupplierID  string `json:"supplier_id"`
	WarehouseID string `json:"warehouse_id,omitempty"`
	// RegisterID names the POS register whose warehouse receives the goods
	// when no warehouse_id is given.
	RegisterID string `json:"register_id,omitempty"`
	// ReceivedDate is the receipt and bill date (YYYY-MM-DD); today when empty.
	ReceivedDate string             `json:"received_date,omitempty"`
	Reference    string             `json:"reference,omitempty"`
	Notes        string             `json:"notes,omitempty"`
	Lines        []QuickReceiveLine `json:"lines"`
}

// QuickReceiveResult names the goods receipt and the draft bill (numbered
// by finance when it is issued).
type QuickReceiveResult struct {
	ReceiptID     string  `json:"receipt_id"`
	ReceiptNumber string  `json:"receipt_number"`
	BillID        string  `json:"bill_id"`
	Total         float64 `json:"total"`
	// AlreadyReceived is true for a retry of a receipt already posted.
	AlreadyReceived bool     `json:"already_received,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}

// ReturnToSupplierLine is part of a receipt line sent back: the receipt line
// of its purchase order line (po_line_id), else of its product (and
// variant), taking the receipt's lines of it in order.
type ReturnToSupplierLine struct {
	PurchaseOrderLineID string  `json:"po_line_id,omitempty"`
	ProductID           string  `json:"product_id,omitempty"`
	VariantID           string  `json:"variant_id,omitempty"`
	Quantity            float64 `json:"quantity"`
	// SerialNumbers are the units of a serial-tracked line sent back, from
	// those the receipt brought in.
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	// Line is the index (from 0) of the receipt line the units come from,
	// for a receipt holding the same order line or product on several lines
	// (another batch, another cost); po_line_id and product_id, when given,
	// must match it.
	Line *int `json:"line,omitempty"`
}

// ReturnToSupplierRequest sends goods of a posted receipt back to its
// supplier from the warehouse they were received into, in one transaction:
// the stock leaves at its current cost, goods received not invoiced is
// debited with what the receipt accrued for them, the receipt's draft bill
// drops them (or, once that bill is issued, a draft supplier credit note is
// raised for them), and with Replace the order expects them again.
type ReturnToSupplierRequest struct {
	ReceiptID string `json:"receipt_id"`
	// ReturnID is the client's id for this return; a retry with the same id
	// returns nothing twice.
	ReturnID string `json:"return_id"`
	// ReturnedDate is the day the goods left (YYYY-MM-DD); today when empty.
	ReturnedDate string `json:"returned_date,omitempty"`
	// Replace says the supplier will send the goods again: the order's lines
	// get the quantities back as still to receive.
	Replace bool                   `json:"replace,omitempty"`
	Reason  string                 `json:"reason,omitempty"`
	Lines   []ReturnToSupplierLine `json:"lines"`
}

// ReturnToSupplierResult names what the return changed.
type ReturnToSupplierResult struct {
	ReturnID      string `json:"return_id"`
	ReceiptID     string `json:"receipt_id"`
	ReceiptNumber string `json:"receipt_number"`
	// Value is what the receipt had accrued for the returned goods, in the
	// company currency.
	Value float64 `json:"value"`
	// BillID is the receipt's draft bill the goods were taken off.
	BillID string `json:"bill_id,omitempty"`
	// CreditNoteID is the draft supplier credit note raised against the
	// receipt's issued bill.
	CreditNoteID        string `json:"credit_note_id,omitempty"`
	PurchaseOrderID     string `json:"purchase_order_id,omitempty"`
	PurchaseOrderStatus string `json:"purchase_order_status,omitempty"`
	// AlreadyReturned is true for a retry of a return already posted.
	AlreadyReturned bool `json:"already_returned,omitempty"`
}

// BillPurchaseOrderRequest records the supplier's one invoice for an order
// whose goods came in several receipts: the order's draft receipt bills are
// issued together under the invoice's reference and date, once they add up
// to its total. Each bill still clears its own receipt.
type BillPurchaseOrderRequest struct {
	PurchaseOrderID    string `json:"purchase_order_id"`
	SupplierInvoiceRef string `json:"supplier_invoice_ref"`
	// InvoiceDate and DueDate (YYYY-MM-DD) are the invoice's; the bills
	// keep theirs when empty.
	InvoiceDate string `json:"invoice_date,omitempty"`
	DueDate     string `json:"due_at,omitempty"`
	// Total is the invoice's total; the draft bills must add up to it.
	Total float64 `json:"total"`
}

// BillPurchaseOrderResult lists the bills issued (or sent to their
// approvers) and their total.
type BillPurchaseOrderResult struct {
	PurchaseOrderID string                  `json:"purchase_order_id"`
	Bills           []BillPurchaseOrderBill `json:"bills"`
	Total           float64                 `json:"total"`
}

// BillPurchaseOrderBill is one receipt's bill after the call.
type BillPurchaseOrderBill struct {
	ID        string  `json:"id"`
	ReceiptID string  `json:"receipt_id"`
	Status    string  `json:"status"`
	Total     float64 `json:"total"`
}
