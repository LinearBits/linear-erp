package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type BaseModel = store.BaseModel

// ─── Request types ────────────────────────────────────────────────────────────

// CreateJournalEntryRequest is a posting from another module (the finance
// posting port): balanced lines, posted at once, found again by its
// reference.
type CreateJournalEntryRequest struct {
	TenantID        string `json:"tenant_id"`
	CompanyID       string `json:"company_id"`
	Description     string `json:"description"`
	JournalType     string `json:"journal_type"`
	ReferenceType   string `json:"reference_type"`
	ReferenceID     string `json:"reference_id"`
	ReferenceNumber string `json:"reference_number"`
	// DedupeKey is the posting's identity: a retry with the same key answers
	// with the journal already posted for it.
	DedupeKey   string `json:"dedupe_key"`
	Entries     string `json:"entries"`
	JournalDate string `json:"journal_date"`
	Notes       string `json:"notes"`
	// CostSource is where the entry comes from; a line's own wins over it.
	CostSource plugincaps.CostSource `json:"cost_source,omitzero"`
}

// ProcessInvoiceAccountingRequest journals a saved invoice (its save hook).
type ProcessInvoiceAccountingRequest struct {
	InvoiceID string `json:"invoice_id"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

// ProcessPaymentAccountingRequest journals a completed payment (its save hook).
type ProcessPaymentAccountingRequest struct {
	PaymentID string `json:"payment_id"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

// VoidPaymentAccountingRequest voids a completed receipt or disbursement
// (voidPaymentAccounting).
type VoidPaymentAccountingRequest struct {
	PaymentID string `json:"payment_id"`
	Reason    string `json:"reason"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

type GetFinanceMetricsRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

type ProcessExpenseAccountingRequest struct {
	ExpenseID string `json:"expense_id"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

type SubmitExpenseForApprovalRequest struct {
	ExpenseID string `json:"expense_id"`
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
}

// ApproveExpenseRequest approves one pending Expense (approveExpense).
type ApproveExpenseRequest struct {
	ExpenseID string `json:"expense_id"`
}

// RejectExpenseRequest rejects one pending Expense with the reviewer's reason
// (rejectExpense).
type RejectExpenseRequest struct {
	ExpenseID string `json:"expense_id"`
	Reason    string `json:"reason"`
}

// CancelExpenseRequest abandons a draft or pending expense, or takes back a
// booked one (cancelExpense).
type CancelExpenseRequest struct {
	ExpenseID string `json:"expense_id"`
	// Reason is kept with the expense and on the journals that reverse it.
	Reason string `json:"reason,omitempty"`
}

// ─── Response types ───────────────────────────────────────────────────────────

type AccountingResponse struct {
	Success           bool    `json:"success"`
	JournalID         string  `json:"journal_id,omitempty"`
	Message           string  `json:"message,omitempty"`
	UsedLogic         bool    `json:"used_logic,omitempty"`
	PolicySource      string  `json:"policy_source,omitempty"`
	AmountTolerance   float64 `json:"amount_tolerance,omitempty"`
	DateToleranceDays int     `json:"date_tolerance_days,omitempty"`
	// BudgetWarnings lists the budgets this posting exceeds (enforcement
	// mode "warn"; in "block" mode the posting is refused instead).
	BudgetWarnings []string `json:"budget_warnings,omitempty"`
}

type ProcessExpenseAccountingResponse struct {
	Success   bool   `json:"success"`
	JournalID string `json:"journal_id,omitempty"`
}

// GetFinanceMetricsResponse is the finance dashboard's document figures, in
// base currency (camelCase JSON, the dashboard's contract). Unpaid and overdue
// amounts are the receivables subledger's open sales invoices, which agree
// with the receivables control account; balances and profit are the
// statements' (reports module).
type GetFinanceMetricsResponse struct {
	TotalInvoiced         float64 `json:"totalInvoiced"`
	InvoicesCount         int     `json:"invoicesCount"`
	UnpaidAmount          float64 `json:"unpaidAmount"`
	UnpaidCount           int     `json:"unpaidCount"`
	OverdueAmount         float64 `json:"overdueAmount"`
	OverdueCount          int     `json:"overdueCount"`
	TotalPayments         float64 `json:"totalPayments"`
	PendingPaymentsAmount float64 `json:"pendingPaymentsAmount"`
	PendingPaymentsCount  int     `json:"pendingPaymentsCount"`
	CollectionRate        float64 `json:"collectionRate"`
	Currency              string  `json:"currency"`
}

type ConvertCurrencyRequest struct {
	Amount float64 `json:"amount"`
	From   string  `json:"from"`
	To     string  `json:"to"`
}

// FiscalPeriodRequest names a fiscal period to close, reopen or lock.
type FiscalPeriodRequest struct {
	PeriodID string `json:"period_id"`
	// Reason is required to reopen a closed period.
	Reason string `json:"reason"`
}

// PostJournalRequest posts a draft manual journal (postJournal).
type PostJournalRequest struct {
	JournalID string `json:"journal_id"`
}

// ReverseJournalRequest reverses a posted manual journal (reverseJournal).
type ReverseJournalRequest struct {
	JournalID string `json:"journal_id"`
	// ReversalDate (YYYY-MM-DD) dates the reversing entry; blank is today.
	ReversalDate string `json:"reversal_date,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// SeedChartOfAccountsRequest loads the standard chart into the caller's company.
type SeedChartOfAccountsRequest struct{}

// SeedChartOfAccountsResponse counts the standard accounts added and those
// the chart already had.
type SeedChartOfAccountsResponse struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
}

// SetPostingAccountRequest maps a posting symbol to an account of the company.
type SetPostingAccountRequest struct {
	Symbol    string `json:"symbol"`
	AccountID string `json:"account_id"`
}

// ApplyCreditNoteRequest applies a credit note to an invoice of the same party.
// Amount 0 applies the smaller of the two open amounts; Date (YYYY-MM-DD)
// defaults to today.
type ApplyCreditNoteRequest struct {
	CreditNoteID string  `json:"credit_note_id"`
	InvoiceID    string  `json:"invoice_id"`
	Amount       float64 `json:"amount,omitempty"`
	Date         string  `json:"date,omitempty"`
	// IdempotencyKey makes a retry return the first application.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// AllocatePaymentRequest applies a payment's unapplied part to an invoice of
// the same party. Amount 0 applies as much as both allow. Date (YYYY-MM-DD)
// defaults to today.
type AllocatePaymentRequest struct {
	PaymentID      string  `json:"payment_id"`
	InvoiceID      string  `json:"invoice_id"`
	Amount         float64 `json:"amount,omitempty"`
	Date           string  `json:"date,omitempty"`
	IdempotencyKey string  `json:"idempotency_key,omitempty"`
}

// AllocationResponse is the allocation made and the invoice's balance after it.
type AllocationResponse struct {
	Success           bool    `json:"success"`
	AllocationID      string  `json:"allocation_id"`
	InvoiceID         string  `json:"invoice_id"`
	Amount            float64 `json:"amount"`
	InvoiceBalanceDue float64 `json:"invoice_balance_due"`
}

// InvoiceSettlement is part of an invoice settled by a payment, and what is
// due on the invoice after it.
type InvoiceSettlement struct {
	InvoiceID  string  `json:"invoice_id"`
	Amount     float64 `json:"amount"`
	BalanceDue float64 `json:"balance_due"`
	SaleID     string  `json:"sale_id,omitempty"` // a POS sale's invoice
}

// SubledgerReconciliationRequest asks for the subledger check as of a date
// (YYYY-MM-DD; today when empty).
type SubledgerReconciliationRequest struct {
	AsOf string `json:"as_of,omitempty"`
}

// SubledgerSide compares a subledger (the sum of its open items) with its
// control account in the general ledger.
type SubledgerSide struct {
	Subledger      float64 `json:"subledger"`
	ControlAccount string  `json:"control_account_id"`
	Ledger         float64 `json:"ledger"`
	// UnrealizedFX is the part of Ledger that foreign-currency revaluation
	// posted (reversed the next day): no open item carries it.
	UnrealizedFX float64 `json:"unrealized_fx,omitempty"`
	// Difference is Ledger less UnrealizedFX less Subledger.
	Difference float64 `json:"difference"`
}

// SubledgerReconciliation is the receivables and payables check.
type SubledgerReconciliation struct {
	AsOf       string        `json:"as_of"`
	Receivable SubledgerSide `json:"receivable"`
	Payable    SubledgerSide `json:"payable"`
	Balanced   bool          `json:"balanced"`
}

// ApplyPaymentToOpenInvoicesRequest applies a payment to its party's open
// invoices or bills, oldest due first.
type ApplyPaymentToOpenInvoicesRequest struct {
	PaymentID string `json:"payment_id"`
}

// ApplyPaymentToOpenInvoicesResponse is what was applied and what stays
// unapplied.
type ApplyPaymentToOpenInvoicesResponse struct {
	Allocations []InvoiceSettlement `json:"allocations"`
	Unapplied   float64             `json:"unapplied"`
}

// GetOpenItemsRequest lists a subledger's open items: side "receivable" or
// "payable", optionally one party's, as of a date (YYYY-MM-DD; now when empty).
type GetOpenItemsRequest struct {
	Side    string `json:"side"`
	PartyID string `json:"party_id,omitempty"`
	AsOf    string `json:"as_of,omitempty"`
}

// OpenItem is an open invoice, bill or credit note (kind "invoice") or a
// payment's unapplied part (kind "payment"), in base currency: positive what
// the party owes (or is owed on a bill), negative its credits. ForeignAmount
// is the same balance in the document's own Currency, the unit an allocation
// is entered in (AllocatePaymentRequest.Amount).
type OpenItem struct {
	Kind          string  `json:"kind"`
	ID            string  `json:"id"`
	Type          string  `json:"type"`
	Number        string  `json:"number"`
	PartyID       string  `json:"party_id"`
	PartyName     string  `json:"party_name"`
	Date          string  `json:"date"`
	DueDate       string  `json:"due_date"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	ForeignAmount float64 `json:"foreign_amount"`
}

// GetOpenItemsResponse is the open items and their total.
type GetOpenItemsResponse struct {
	AsOf  string     `json:"as_of"`
	Items []OpenItem `json:"items"`
	Total float64    `json:"total"`
}

// FXRevaluationRequest revalues open foreign-currency items as of a date.
type FXRevaluationRequest struct {
	AsOf string `json:"as_of"`
}

// FXRevaluationResult is the revaluation posted for a date: GainLoss is the
// unrealized gain (negative: loss) over Items open foreign-currency items.
type FXRevaluationResult struct {
	AsOf          string  `json:"as_of"`
	JournalID     string  `json:"journal_id,omitempty"`
	Items         int     `json:"items"`
	GainLoss      float64 `json:"gain_loss"`
	AlreadyPosted bool    `json:"already_posted,omitempty"`
}
