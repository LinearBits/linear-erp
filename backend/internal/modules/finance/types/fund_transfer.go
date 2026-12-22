package types

import "time"

// Kinds of a fund transfer: money the user moved between two accounts, or a
// card processor's payout that settles card clearing.
const (
	FundTransferKindTransfer       = "transfer"
	FundTransferKindCardSettlement = "card_settlement"
)

const (
	FundTransferPosted = "posted"
	FundTransferVoided = "voided"
)

// TransferFundsRequest moves Amount from one of the company's own accounts to
// another. The fee is on top: Amount and FeeAmount, both in Currency, leave
// FromAccountID, and Amount arrives in ToAccountID. When the accounts are in
// different currencies, ReceivedAmount in ReceivedCurrency is what arrives.
type TransferFundsRequest struct {
	FromAccountID    string  `json:"from_account_id"`
	ToAccountID      string  `json:"to_account_id"`
	Amount           float64 `json:"amount"`
	Currency         string  `json:"currency,omitempty"` // empty: the company's base currency
	ReceivedAmount   float64 `json:"received_amount,omitempty"`
	ReceivedCurrency string  `json:"received_currency,omitempty"` // empty: Currency
	FeeAmount        float64 `json:"fee_amount,omitempty"`
	FeeAccountID     string  `json:"fee_account_id,omitempty"` // empty: the bank_charges posting account
	Date             string  `json:"date,omitempty"`           // YYYY-MM-DD, empty: today
	Reference        string  `json:"reference,omitempty"`
	Notes            string  `json:"notes,omitempty"`
	IdempotencyKey   string  `json:"idempotency_key"`
}

// VoidFundTransferRequest takes a transfer back with a reversing journal.
type VoidFundTransferRequest struct {
	TransferID string `json:"transfer_id"`
	Reason     string `json:"reason"`
}

// FundTransfer is money moved between two of the company's own accounts.
type FundTransfer struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	CompanyID        string     `json:"company_id"`
	TransferNumber   string     `json:"transfer_number"`
	Kind             string     `json:"kind"`
	Status           string     `json:"status"`
	TransferDate     time.Time  `json:"transfer_date"`
	FromAccountID    string     `json:"from_account_id"`
	ToAccountID      string     `json:"to_account_id"`
	Amount           float64    `json:"amount"`
	Currency         string     `json:"currency"`
	ReceivedAmount   float64    `json:"received_amount"`
	ReceivedCurrency string     `json:"received_currency"`
	FeeAmount        float64    `json:"fee_amount"`
	FeeAccountID     string     `json:"fee_account_id,omitempty"`
	Reference        string     `json:"reference"`
	Notes            string     `json:"notes"`
	JournalID        string     `json:"journal_id"`
	VoidJournalID    string     `json:"void_journal_id,omitempty"`
	VoidReason       string     `json:"void_reason,omitempty"`
	VoidedAt         *time.Time `json:"voided_at,omitempty"`
	VoidedByID       string     `json:"voided_by_id,omitempty"`
	CreatedByID      string     `json:"created_by_id,omitempty"`
	// AlreadyRecorded marks the answer to a repeated request: nothing was
	// posted again.
	AlreadyRecorded bool `json:"already_recorded,omitempty"`
}
