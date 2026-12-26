package plugincaps

import "context"

// Money a customer pays before the sale it is for, provided by finance.
//
// CapDepositHolding is what a module with its own deposit rules needs (a
// booking or a ticket reservation): hold the money, then let go of it. It
// decides how much, when and which way; finance keeps the money, the ledger and
// the drawer right. CapOrderDeposits is the same with what sales needs to show
// and carry the deposits of its orders and quotations.
const (
	CapDepositHolding = "finance.deposit_holding"
	CapOrderDeposits  = "finance.order_deposits"
)

// DepositOwner is the document a deposit is held for: its type (sales_order,
// quotation, booking, ...), its id and the number people know it by.
type DepositOwner struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Number string `json:"number,omitempty"`
}

// The document types sales holds deposits for.
const (
	DepositForSalesOrder = "sales_order"
	DepositForQuotation  = "quotation"
)

// DepositForOnlineOrder is what a guest paid on the ordering page before a till
// rang the order up.
const DepositForOnlineOrder = "online_order"

// HoldDepositRequest takes a deposit. Amount is in the company's currency.
type HoldDepositRequest struct {
	For        DepositOwner
	CustomerID string
	Amount     float64
	// PaymentMethod is cash, a card, a transfer or a cheque. PaymentAccountID
	// is the account the money goes into; empty uses the method's own.
	PaymentMethod    string
	PaymentAccountID string
	// RegisterID and SessionID are the till that took it; cash goes into its
	// drawer.
	RegisterID string
	SessionID  string
	// PaidOn is YYYY-MM-DD; empty is today.
	PaidOn    string
	Reference string
	Notes     string
	// DocumentTotal and DocumentTax are the document's total and the tax in it.
	// A company that books tax when a deposit comes in takes the deposit's
	// share of it; the others ignore both.
	DocumentTotal float64
	DocumentTax   float64
	// IdempotencyKey identifies the deposit: a retry returns the first one.
	IdempotencyKey string
}

// DepositUse is what became of part of a deposit.
type DepositUse struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Amount left the deposit on Day (YYYY-MM-DD).
	Amount float64 `json:"amount"`
	Day    string  `json:"day"`
	// InvoiceID is set when it was applied, RefundID when it was refunded,
	// AccountID and Reason when it was kept, SaleID when a till sale took it.
	SaleID        string `json:"sale_id,omitempty"`
	InvoiceID     string `json:"invoice_id,omitempty"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
	RefundID      string `json:"refund_id,omitempty"`
	RefundNumber  string `json:"refund_number,omitempty"`
	AccountID     string `json:"account_id,omitempty"`
	AccountName   string `json:"account_name,omitempty"`
	Reason        string `json:"reason,omitempty"`
	// RequestKey is the idempotency key of the release that made it.
	RequestKey string `json:"-"`
}

// Deposit is money held for a document. Held is what is left of it.
type Deposit struct {
	ID            string       `json:"id"`
	Number        string       `json:"number"`
	Status        string       `json:"status"`
	PaidOn        string       `json:"paid_on"`
	PaymentMethod string       `json:"payment_method"`
	Reference     string       `json:"reference,omitempty"`
	RegisterID    string       `json:"register_id,omitempty"`
	Amount        float64      `json:"amount"`
	TaxAmount     float64      `json:"tax_amount,omitempty"`
	Held          float64      `json:"held"`
	Uses          []DepositUse `json:"uses"`
	// Replayed is true when an earlier request with the same key took it.
	Replayed bool `json:"replayed,omitempty"`
	// RequestKey is the idempotency key it was taken with.
	RequestKey string `json:"-"`
}

// How a deposit is let go of.
const (
	DepositApplied  = "applied"
	DepositRefunded = "refunded"
	DepositKept     = "kept"
	// DepositSold is held money a till sale took as its tender. The sale's own
	// journal takes it off what the company owes, so the use posts nothing.
	DepositSold = "sold"
)

// ReleaseDepositRequest lets go of money held for a document. Outcome is one of
// DepositApplied (settles InvoiceID), DepositRefunded (paid back), DepositKept
// (the company's own, for Reason) or DepositSold (the tender of SaleID).
type ReleaseDepositRequest struct {
	For DepositOwner
	// DepositID names one of the document's deposits; empty takes them oldest
	// first.
	DepositID string
	Outcome   string
	// Amount is how much; 0 is all that is held.
	Amount float64
	// InvoiceID is the issued invoice it settles.
	InvoiceID string
	// SaleID is the till sale that takes it as its tender.
	SaleID string
	// A refund is paid from the till's drawer (RegisterID and SessionID, by
	// PaymentMethod), or from PaymentAccountID.
	PaymentMethod    string
	PaymentAccountID string
	RegisterID       string
	SessionID        string
	Reference        string
	// ByProvider is a refund the payment provider already made: it leaves the
	// account the deposit came into, and waits for nobody's approval.
	ByProvider bool
	// AccountID is the income account a kept deposit goes to.
	AccountID string
	Reason    string
	// Day is YYYY-MM-DD; empty is today.
	Day            string
	IdempotencyKey string
}

// DepositRelease is what a release did.
type DepositRelease struct {
	Amount float64 `json:"amount"`
	// RefundID and RefundNumber name the refund's payment. Status is pending
	// while it waits for its approvers: nothing left the deposit yet.
	RefundID     string `json:"refund_id,omitempty"`
	RefundNumber string `json:"refund_number,omitempty"`
	Status       string `json:"status"`
	// Held is what the document's deposits still hold.
	Held     float64 `json:"held"`
	Replayed bool    `json:"replayed,omitempty"`
}

// DepositHoldingPort holds and releases deposits. Both join the caller's
// transaction, answer a repeated key with what it did the first time, and
// expect the caller to have locked the document the deposit is for.
type DepositHoldingPort interface {
	HoldDeposit(ctx context.Context, req HoldDepositRequest) (*Deposit, error)
	ReleaseDeposit(ctx context.Context, req ReleaseDepositRequest) (*DepositRelease, error)
	// ReturnSoldDeposit holds again what a till sale took of a document's
	// deposits, when the sale is voided, and returns how much that is.
	ReturnSoldDeposit(ctx context.Context, owner DepositOwner, saleID string) (float64, error)
}

// DocumentDeposits are the deposits of a document, oldest first.
type DocumentDeposits struct {
	Deposits []Deposit
	// Held is what they still hold. AwaitingRefund is the part a refund waiting
	// for its approvers would pay back.
	Held           float64
	AwaitingRefund float64
}

// OrderMoney is where a sales order stands: what its issued invoices bill, and
// what of it was settled, by a deposit or any other way.
type OrderMoney struct {
	Invoiced float64
	Settled  float64
}

// DocumentMoney is what the deposits of a document still hold and, for a sales
// order, what of its issued invoices was settled.
type DocumentMoney struct {
	Held    float64
	Settled float64
}

// OrderDepositsPort is DepositHoldingPort for the sales module.
type OrderDepositsPort interface {
	DepositHoldingPort
	DocumentDeposits(ctx context.Context, owner DepositOwner) (*DocumentDeposits, error)
	OrderMoney(ctx context.Context, orderID string) (OrderMoney, error)
	// DocumentsMoney is where each of the documents of one type stands, by id,
	// for a list of them.
	DocumentsMoney(ctx context.Context, docType string, ids []string) (map[string]DocumentMoney, error)
	// ApplyToOpenInvoices settles the order's issued, unpaid invoices with what
	// its deposits hold, oldest invoice first.
	ApplyToOpenInvoices(ctx context.Context, orderID string) error
	// MoveDeposits carries a document's deposits and refunds over to the one it
	// became.
	MoveDeposits(ctx context.Context, from, to DepositOwner) error
	// ReturnKeptDeposit takes back the decision to keep part of a deposit: it is
	// held for its document again.
	ReturnKeptDeposit(ctx context.Context, owner DepositOwner, useID, reason string) error
}
