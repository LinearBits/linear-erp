package receiving

import (
	"context"
	"time"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
)

// purchaseOrderHead is the locked purchase order a receipt is posted against.
type purchaseOrderHead struct {
	ID, Status, Currency, SupplierID, SupplierName, OrderNumber string
	PaymentTerms                                                string
	// WarehouseID is the warehouse the order is for, when it names one.
	WarehouseID string
}

// orderLine is a locked purchase order line; UnitCost is its net value (after
// its line discount and its share of the header discount) per ordered unit in
// the order's currency.
type orderLine struct {
	ID, ProductID, VariantID, Description string
	Ordered, Received, UnitCost           float64
	BillUnitPrice                         float64
	Unit                                  string
	UnitsPerPack                          float64
}

// Name labels the line in messages.
func (l orderLine) Name() string {
	if l.Description != "" {
		return l.Description
	}
	return "product " + l.ProductID
}

// receiptHead is the goods receipt header recorded before posting.
type receiptHead struct {
	ID, PurchaseOrderID, PurchaseOrderNumber string
	WarehouseID, SupplierID, SupplierName    string
	Number, Notes                            string
	// Currency is the document currency of the line unit costs: the order's
	// for a receipt against a purchase order, the company's for a quick one.
	Currency             string
	ReceivedAt           time.Time
	ReceivedDateExplicit bool
	// PaymentTerms are the purchase order's, for the receipt's bill.
	PaymentTerms string
	// NoBill is set when the company turned off a draft bill per receipt
	// (Settings → Purchasing): accounts payable enters the bill itself.
	NoBill bool
}

// quickReceipt is the header of a receipt without a purchase order (in the
// company currency) and, for a replay, the total it was posted with.
type quickReceipt struct {
	receiptHead
	PostedTotal *float64
}

type postedReceiptSnapshot struct {
	WarehouseID, SupplierName, Currency string
	Total                               *float64
}

// draftBill is the supplier bill every goods receipt leaves for accounts
// payable to check and issue.
type draftBill struct {
	ID           string
	ReceiptID    string
	SupplierID   string
	SupplierName string
	SupplierRef  string
	// Reference names the receipt (and its order) the bill is for, so the
	// draft reads as a document before finance numbers it.
	Reference string
	// PaymentTerms set when the bill falls due ("net_30"); empty leaves it to
	// finance (the supplier's terms, then the company's default).
	PaymentTerms string
	Currency     string
	Date         time.Time
	Notes        string
	Items        []map[string]any
	Total        float64
	// PricesExcludeTax marks a bill priced at stock costs (a receipt without
	// an order): finance adds the tax on top whatever the company's supplier
	// price setting, instead of backing it out of the cost.
	PricesExcludeTax bool
}

// goodsReceiptStore persists goods receipts; every method but InTx runs in
// the caller's transaction.
type goodsReceiptStore interface {
	InTx(ctx context.Context, fn func(context.Context) error) error
	// LockPurchaseOrder locks the order and its lines.
	LockPurchaseOrder(ctx context.Context, scope receiptScope, purchaseOrderID string) (purchaseOrderHead, []orderLine, error)
	CheckWarehouse(ctx context.Context, scope receiptScope, warehouseID string) error
	// BeginReceipt records and locks the header and returns its receipt number
	// (the company's next GRN number for a new receipt); a posted receipt
	// returns its lines so the caller can verify an idempotent replay.
	BeginReceipt(ctx context.Context, scope receiptScope, head receiptHead) (posted bool, number string, lines []receiptLine, err error)
	PostedReceipt(ctx context.Context, scope receiptScope, receiptID, purchaseOrderID string) (postedReceiptSnapshot, bool, error)
	PostedReceiptBillID(ctx context.Context, scope receiptScope, receiptID string) (string, error)
	PurchaseBillHistory(ctx context.Context, scope receiptScope, purchaseOrderID string, decimals int) (map[string]receiptBillHistory, error)
	// ApplyPurchaseOrderReceipt adds the received quantity per order line and
	// returns the order's derived status.
	ApplyPurchaseOrderReceipt(ctx context.Context, scope receiptScope, purchaseOrderID string, received map[string]float64, overReceiptPct float64) (string, error)
	MarkReceived(ctx context.Context, scope receiptScope, receiptID string, lines []receiptLine) error
	SaveReceiptPolicy(ctx context.Context, scope receiptScope, receiptID string, rawPayload map[string]any) error
	// ProductTracking reports whether each product/variant is serial- or
	// batch-tracked (the product's flag or its variant's).
	ProductTracking(ctx context.Context, scope receiptScope, keys []productKey) (map[productKey]lineTracking, error)
	// ExistingSerials returns the given serial numbers already registered in
	// the company.
	ExistingSerials(ctx context.Context, scope receiptScope, serials []string) ([]string, error)
	// RecordTracking registers the lines' serial numbers (available, in the
	// line's warehouse).
	RecordTracking(ctx context.Context, scope receiptScope, head receiptHead, lines []receiptLine) error
	// PrepareQuickReceipt resolves the warehouse: the request's, else the
	// register's, else defaultWarehouse (the company's receiving warehouse).
	PrepareQuickReceipt(ctx context.Context, scope receiptScope, req receivingtypes.QuickReceiveRequest, receivedAt time.Time, defaultWarehouse func(context.Context) (string, error)) (quickReceipt, error)
	CreateDraftBill(ctx context.Context, scope receiptScope, bill draftBill) error
	ReceiptOrderID(ctx context.Context, scope receiptScope, receiptID string) (string, error)
	LockReceipt(ctx context.Context, scope receiptScope, receiptID string) (lockedReceipt, error)
	RecordReturn(ctx context.Context, scope receiptScope, receiptID string, lines []receiptLine, ret supplierReturn) error
	// ReturnReceipt is the number (else id) of another receipt of the
	// company that recorded the return, "" when none did.
	ReturnReceipt(ctx context.Context, scope receiptScope, returnID, exceptReceiptID string) (string, error)
	// ReturnTracking marks returned serials returned.
	ReturnTracking(ctx context.Context, scope receiptScope, returnID string, moves []returnTrackingMove) error
	ReturnPurchaseOrderReceipt(ctx context.Context, scope receiptScope, purchaseOrderID string, returned map[string]float64) (string, error)
	ReceiptBill(ctx context.Context, scope receiptScope, receiptID string) (receiptBillDoc, bool, error)
	UpdateDraftBillItems(ctx context.Context, billID string, items []map[string]any) error
	CreateSupplierCreditNote(ctx context.Context, scope receiptScope, note supplierCreditNote) error
	OrderReceiptIDs(ctx context.Context, scope receiptScope, purchaseOrderID string) ([]string, error)
	UpdateBill(ctx context.Context, billID string, patch map[string]any) (map[string]any, error)
	// DefaultWarehouseID is the company's default warehouse: its oldest active
	// one (an inactive one only when none is active), "" when it has none.
	DefaultWarehouseID(ctx context.Context, scope receiptScope) (string, error)
}

// invoiceCreator is the Invoice entity service (with finance's pricing and
// validation hooks).
type invoiceCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}
