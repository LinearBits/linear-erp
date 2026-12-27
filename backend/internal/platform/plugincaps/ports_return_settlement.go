package plugincaps

import (
	"context"
	"time"
)

// CapReturnSettlement is the capability key for giving a customer their money,
// credit or goods back for what they returned (sales module).
const CapReturnSettlement = "sales.return_settlement"

// How a return ends.
const (
	// ReturnOutcomeRefund pays the money back.
	ReturnOutcomeRefund = "refund"
	// ReturnOutcomeStoreCredit keeps it as store credit, spent at the till.
	ReturnOutcomeStoreCredit = "store_credit"
	// ReturnOutcomeCreditNote takes it off what the customer owes, or leaves it
	// on their account.
	ReturnOutcomeCreditNote = "credit_note"
	// ReturnOutcomeReplacement credits the goods and orders the same again.
	ReturnOutcomeReplacement = "replacement"
)

// ReturnSource is what the customer bought the goods on: a till sale or a
// sales invoice.
type ReturnSource struct {
	SaleID    string `json:"sale_id,omitempty"`
	InvoiceID string `json:"invoice_id,omitempty"`
}

// ReturnSourceLine is one line of the sale or invoice. SerialNumbers and
// Batches are the units the customer still has.
type ReturnSourceLine struct {
	Line          int          `json:"line"`
	ProductID     string       `json:"product_id,omitempty"`
	VariantID     string       `json:"variant_id,omitempty"`
	Name          string       `json:"name"`
	SKU           string       `json:"sku,omitempty"`
	Sold          float64      `json:"sold"`
	Returnable    float64      `json:"returnable"`
	UnitPrice     float64      `json:"unit_price"`
	SerialNumbers []string     `json:"serial_numbers,omitempty"`
	Batches       []StockBatch `json:"batches,omitempty"`
	// Parts are what one unit of a bundle was made of when it was sold at the
	// till.
	Parts []ProductPart `json:"-"`
}

// ReturnDocument is a sale or invoice as a return sees it. Outcomes are the
// ways a return of it can end.
type ReturnDocument struct {
	ReturnSource
	Number       string             `json:"number"`
	CustomerID   string             `json:"customer_id,omitempty"`
	CustomerName string             `json:"customer_name,omitempty"`
	Currency     string             `json:"currency,omitempty"`
	Outcomes     []string           `json:"outcomes"`
	Lines        []ReturnSourceLine `json:"lines"`
}

// ReturnSettlementLine is part of a line that came back in one condition.
// IntoStock says the goods go in stock, whatever their condition.
type ReturnSettlementLine struct {
	Line          int
	Quantity      float64
	Condition     string
	IntoStock     bool
	SerialNumbers []string
	Batches       []StockBatch
}

// ReturnSettlement asks for the return of goods that arrived to be settled.
// RequestID makes a repeated till return the first one.
type ReturnSettlement struct {
	Source               ReturnSource
	RequestID            string
	RequestNumber        string
	RequestedAt          *time.Time
	Reason               string
	Outcome              string
	RestockingFeePercent float64
	// RestockingFeeGiven marks the fee as decided by a person: see
	// ValidateReturnRequest.
	RestockingFeeGiven bool
	Lines              []ReturnSettlementLine

	// A till sale's refund: how, and the open register session paying cash.
	RefundMethod            string
	RegisterID              string
	SessionID               string
	CardRefundConfirmed     bool
	CardRefundReference     string
	ApprovalToken           string
	WindowOverrideToken     string
	CashRefundApprovalToken string
	// An invoice's refund: the cash or bank account it is paid from.
	PaymentAccountID string
	Reference        string
}

// ReturnSettled is what settling a return produced.
type ReturnSettled struct {
	// DocumentType and DocumentID are the document whose stock movements
	// brought the goods in: a return or a credit note.
	DocumentType string `json:"-"`
	DocumentID   string `json:"-"`

	Currency      string  `json:"currency,omitempty"`
	Credited      float64 `json:"credited"`
	RestockingFee float64 `json:"restocking_fee"`
	// RestockingFeePercent is the fee that was kept: a till sale's store
	// policy may put a fee nobody typed up.
	RestockingFeePercent float64 `json:"restocking_fee_percent"`

	ReturnID               string `json:"return_id,omitempty"`
	ReturnNumber           string `json:"return_number,omitempty"`
	CreditNoteID           string `json:"credit_note_id,omitempty"`
	CreditNoteNumber       string `json:"credit_note_number,omitempty"`
	RefundPaymentID        string `json:"refund_payment_id,omitempty"`
	RefundPaymentNumber    string `json:"refund_payment_number,omitempty"`
	RefundPending          bool   `json:"refund_pending,omitempty"`
	ReplacementOrderID     string `json:"replacement_order_id,omitempty"`
	ReplacementOrderNumber string `json:"replacement_order_number,omitempty"`
}

// ReturnSettlementPort settles returned goods through the existing till
// return, credit note, refund and sales order services, in the caller's
// transaction. Each checks what the caller may do itself.
type ReturnSettlementPort interface {
	// ReturnDocument is the sale or invoice with what is left to return of it.
	ReturnDocument(ctx context.Context, source ReturnSource) (*ReturnDocument, error)
	SettleReturn(ctx context.Context, req ReturnSettlement) (*ReturnSettled, error)
	// CreditNoteInForce reports whether the credit note still stands.
	CreditNoteInForce(ctx context.Context, creditNoteID string) (bool, error)
}

// CustomerRefundRequest pays a customer's credit back out of a cash or bank
// account. CreditNoteID is the credit it pays back.
type CustomerRefundRequest struct {
	CustomerID       string
	CreditNoteID     string
	Amount           float64
	Currency         string
	PaymentAccountID string
	Reference        string
	Notes            string
	IdempotencyKey   string
}

// CustomerRefundResult is the refund payment. Pending says an approval chain
// holds it.
type CustomerRefundResult struct {
	PaymentID     string
	PaymentNumber string
	Pending       bool
}

// CustomerRefundPort is served by the CapFinanceReceivables provider
// (pluginkit.CustomerRefundFromRegistry).
type CustomerRefundPort interface {
	RefundCustomerCredit(ctx context.Context, req CustomerRefundRequest) (*CustomerRefundResult, error)
}
