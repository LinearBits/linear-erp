package types

import "time"

// Refund payment types: a customer's credit paid back to them (money out) and
// a supplier's debit balance paid back by them (money in).
const (
	PaymentTypeCustomerRefund = "customer_refund"
	PaymentTypeSupplierRefund = "supplier_refund"
)

// Money taken before the sale: what a customer paid for an order, a quotation
// or a booking, and what was paid back of it.
const (
	PaymentTypeCustomerDeposit = "customer_deposit"
	PaymentTypeDepositRefund   = "deposit_refund"
)

// CreditRefundAllocation is the part of a credit (an issued credit note or the
// unapplied part of a payment) that a refund paid back. Amount is in the
// credit's currency, which is the refund's.
type CreditRefundAllocation struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	CompanyID   string    `json:"company_id"`
	RefundID    string    `json:"refund_id"`
	SourceType  string    `json:"source_type"`
	SourceID    string    `json:"source_id"`
	Amount      float64   `json:"amount"`
	AllocatedOn time.Time `json:"allocated_on"`
	CreatedBy   string    `json:"created_by,omitempty"`
}

// RefundCreditRequest pays a party's credit balance back (refundCredit). Side
// "receivable" pays a customer their credit out of a cash or bank account;
// "payable" takes in what a supplier owes back. Amount is in Currency (blank
// is the company base currency) and cannot exceed the credit open in it.
type RefundCreditRequest struct {
	Side    string  `json:"side"`
	PartyID string  `json:"party_id"`
	Amount  float64 `json:"amount"`
	// Currency is the credit's currency; blank is the base currency.
	Currency string `json:"currency,omitempty"`
	// PaymentAccountID is the cash or bank account (id or code) the money
	// leaves (customer) or arrives in (supplier).
	PaymentAccountID string `json:"payment_account_id"`
	// Date (YYYY-MM-DD) dates the refund and its journal; blank is today.
	Date      string `json:"date,omitempty"`
	Reference string `json:"reference,omitempty"`
	Notes     string `json:"notes,omitempty"`
	// SourceIDs narrows the credits refunded to these credit notes and
	// payments (oldest first among them); empty refunds the oldest first.
	SourceIDs []string `json:"source_ids,omitempty"`
	// IdempotencyKey identifies the refund: a retry returns the first one.
	IdempotencyKey string `json:"idempotency_key"`
}

// RefundedCredit is one credit a refund paid back, and how much of it.
type RefundedCredit struct {
	Kind   string  `json:"kind"`
	ID     string  `json:"id"`
	Number string  `json:"number"`
	Amount float64 `json:"amount"`
}

// RefundCreditResponse is the refund payment and what it consumed. Remaining
// is the credit still open in its currency. When a supplier_payment approval
// chain holds a supplier refund, Status is "pending", ApprovalID names the
// approval request, and no journal or credit consumption has happened yet.
type RefundCreditResponse struct {
	PaymentID     string           `json:"payment_id"`
	PaymentNumber string           `json:"payment_number"`
	Status        string           `json:"status,omitempty"`
	ApprovalID    string           `json:"approval_id,omitempty"`
	JournalID     string           `json:"journal_id"`
	Amount        float64          `json:"amount"`
	Currency      string           `json:"currency"`
	Credits       []RefundedCredit `json:"credits"`
	Remaining     float64          `json:"remaining"`
	// AlreadyRecorded is true when an earlier request with the same
	// idempotency key made this refund.
	AlreadyRecorded bool `json:"already_recorded,omitempty"`
}

// GetRefundableCreditRequest asks what credit a customer (side "receivable")
// or supplier (side "payable") has that can be refunded.
type GetRefundableCreditRequest struct {
	Side    string `json:"side"`
	PartyID string `json:"party_id"`
}

// RefundableSource is one open credit: an issued credit note ("credit_note")
// or a payment's unapplied part ("payment"), with what is left of it.
type RefundableSource struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Number string `json:"number"`
	// Date is the credit's day (YYYY-MM-DD) in the company's timezone.
	Date      string  `json:"date"`
	Available float64 `json:"available"`
}

// RefundableCurrency is the credit open in one currency, its sources oldest
// first (the order a refund consumes them).
type RefundableCurrency struct {
	Currency  string             `json:"currency"`
	Available float64            `json:"available"`
	Sources   []RefundableSource `json:"sources"`
	// AwaitingApproval is what the party's refunds held for their approval
	// chain add up to in this currency: credit is not reserved for them, so
	// approving them uses what is available then.
	AwaitingApproval float64 `json:"awaiting_approval,omitempty"`
}

// RefundableCredit is a party's refundable credit by currency, the base
// currency first.
type RefundableCredit struct {
	Side         string               `json:"side"`
	PartyID      string               `json:"party_id"`
	BaseCurrency string               `json:"base_currency"`
	Currencies   []RefundableCurrency `json:"currencies"`
}
