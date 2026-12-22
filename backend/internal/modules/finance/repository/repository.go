package repository

import (
	"time"

	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

type AccountBalance struct {
	AccountCode string  `json:"account_code"`
	AccountName string  `json:"account_name"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Balance     float64 `json:"balance"`
}

// LedgerAggregateRow is one GROUP BY account_id row from the transaction_ledgers
// aggregate query used by the trial balance, balance sheet, and P&L reports.
type LedgerAggregateRow struct {
	AccountID      string  `json:"account_id"`
	AccountCode    string  `json:"account_code"`
	AccountName    string  `json:"account_name"`
	AccountType    string  `json:"account_type"`
	AccountSubtype string  `json:"account_subtype"`
	Debit          float64 `json:"debit"`
	Credit         float64 `json:"credit"`
}

// LedgerSourceRow is one account's debit/credit totals from one kind of
// source document (see AggregateLedgerSources).
type LedgerSourceRow struct {
	AccountID string
	Source    string
	Debit     float64
	Credit    float64
}

type FinanceRepository interface {
	// Direct operations.
	CreateJournal(ctx context.Context, journal *financetypes.Journal) error
	CreateJournalWithEntries(ctx context.Context, journal *financetypes.Journal, entries []financetypes.TransactionLedger) error
	// LockFiscalPeriods share-locks the company's fiscal periods in the caller's
	// transaction, so a period cannot close while a posting checks it.
	LockFiscalPeriods(ctx context.Context, tenantID, companyID string) error
	// LockFiscalPeriodsForTransition reserves the periods exclusively in the
	// same order as journal posting, including when a close posts revaluation.
	LockFiscalPeriodsForTransition(ctx context.Context, tenantID, companyID string) error
	// PostDraftJournal numbers and posts a draft journal with its ledger lines.
	PostDraftJournal(ctx context.Context, journal *financetypes.Journal, entries []financetypes.TransactionLedger) error
	// GetJournalByDedupeKey returns the company's journal posted under the
	// dedupe key, or nil.
	GetJournalByDedupeKey(ctx context.Context, tenantID, companyID, key string) (*financetypes.Journal, error)
	GetAccountBalance(ctx context.Context, tenantID, companyID, accountID string) (*AccountBalance, error)
	// GetAccountBalancesByLedger returns account_id -> balance by summing ledger entries (debit - credit) in SQL.
	GetAccountBalancesByLedger(ctx context.Context, tenantID, companyID string) (map[string]float64, error)
	// AggregateLedgers returns SUM(debit)/SUM(credit) per account_id in a single SQL GROUP BY query,
	// with optional date range filters (dateFrom/dateTo may be empty strings to skip).
	// This replaces the listAll("TransactionLedger") + Go-side SUM pattern in the reports service.
	AggregateLedgers(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]LedgerAggregateRow, error)
	// AggregateLedgerSources sums the given accounts' posted lines over the
	// window per account and source document kind.
	AggregateLedgerSources(ctx context.Context, tenantID, companyID, dateFrom, dateTo string, accountIDs []string) ([]LedgerSourceRow, error)
	// PostingAccount is the active account the company's posting profile maps
	// symbol to ("" when none); PostingAccounts is the whole profile.
	PostingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error)
	PostingAccounts(ctx context.Context, tenantID, companyID string) (map[string]string, error)
	// ActivePostingAccounts is PostingAccount for several symbols at once.
	ActivePostingAccounts(ctx context.Context, tenantID, companyID string, symbols []string) (map[string]string, error)
	SetPostingAccount(ctx context.Context, tenantID, companyID, symbol, accountID, userID string) error

	// The receivables and payables subledger: allocations of payments, credit
	// notes and returns to invoices and bills, and the balances that follow.
	CreateInvoiceAllocation(ctx context.Context, a *financetypes.InvoiceAllocation) error
	VoidInvoiceAllocations(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error)
	InvoiceAllocationsFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error)
	ReceivableBalance(ctx context.Context, tenantID, companyID, customerID string) (float64, error)
	PayableBalance(ctx context.Context, tenantID, companyID, supplierID string) (float64, error)
	ControlAccountBalanceAsOf(ctx context.Context, tenantID, companyID, accountID string, asOf time.Time) (float64, error)
	// ControlAccountRevaluationAsOf is the part of that balance posted by foreign-currency revaluation.
	ControlAccountRevaluationAsOf(ctx context.Context, tenantID, companyID, accountID string, asOf time.Time) (float64, error)
	// OpeningStockBooked is the opening stock value on inventory accounts;
	// JournalsDatedThrough counts the posted journals dated up to a day that do
	// not post to opening balance equity.
	OpeningStockBooked(ctx context.Context, tenantID, companyID, equityAccountID string, accountIDs []string) (map[string]float64, error)
	JournalsDatedThrough(ctx context.Context, tenantID, companyID, equityAccountID string, day time.Time) (int, error)
	OpenItems(ctx context.Context, tenantID, companyID, side string, asOf time.Time) ([]financetypes.OpenItemRow, error)
	// PartyOpenItems is OpenItems of one customer or supplier.
	PartyOpenItems(ctx context.Context, tenantID, companyID, side, partyID string, asOf time.Time) ([]financetypes.OpenItemRow, error)
	// UnappliedReceiptIDs are a customer's receipts with an unapplied part,
	// oldest first; CustomerStatementLines what moved the customer's
	// receivable between two days (inclusive) in timezone.
	UnappliedReceiptIDs(ctx context.Context, tenantID, companyID, customerID string) ([]string, error)
	// UnappliedDisbursementIDs are the payments to a supplier with an
	// unapplied part, oldest first.
	UnappliedDisbursementIDs(ctx context.Context, tenantID, companyID, supplierID string) ([]string, error)
	// Refunds of credit balances: what a refund paid back of a credit note
	// or of a payment's unapplied part (credit_refund_allocations), live
	// until the refund is voided. RefundablePaymentIDs are a party's
	// payments with an unapplied part, oldest first.
	CreateCreditRefundAllocation(ctx context.Context, a *financetypes.CreditRefundAllocation) error
	CreditRefundAllocationsFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.CreditRefundAllocation, error)
	CreditRefundAllocationsOf(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.CreditRefundAllocation, error)
	VoidCreditRefundAllocations(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.CreditRefundAllocation, error)
	RefundablePaymentIDs(ctx context.Context, tenantID, companyID, side, partyID string) ([]string, error)
	// CustomerStatementReturnIDs are the returns credited to the customer's
	// invoices; CustomerStatementLines numbers their moves from returnNumbers.
	CustomerStatementReturnIDs(ctx context.Context, tenantID, companyID, customerID string) ([]string, error)
	CustomerStatementLines(ctx context.Context, tenantID, companyID, customerID string, from, to time.Time, timezone string, returnNumbers map[string]string) ([]financetypes.StatementMove, error)
	// CompanyBaseCurrency is the company's base currency (companies.currency);
	// LatestExchangeRate the rate converting from into to in force on date.
	CompanyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error)
	LatestExchangeRate(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error)
	GetPaymentByID(ctx context.Context, tenantID, companyID, paymentID string) (*financetypes.Payment, error)

	// Bank reconciliation: statement lines imported per bank or cash account,
	// matched to the posted ledger lines on it.
	InsertBankStatementLines(ctx context.Context, tenantID, companyID string, lines []financetypes.BankStatementLine) (int, error)
	BankStatementLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankStatementLine, error)
	LockBankStatementLine(ctx context.Context, tenantID, companyID, id string) (*financetypes.BankStatementLine, error)
	SetBankStatementMatch(ctx context.Context, tenantID, companyID, id, ledgerID, userID string) error
	ClearBankStatementMatchesOfJournal(ctx context.Context, tenantID, companyID, journalID string) error
	BankLedgerLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankLedgerLine, error)
	BankLedgerLine(ctx context.Context, tenantID, companyID, accountID, ledgerID string) (*financetypes.BankLedgerLine, error)
	UpdatePaymentStatus(ctx context.Context, tenantID, companyID, paymentID, status, reason string, voided bool, voidedByID string) error
	// AggregateFinanceMetrics returns dashboard finance KPIs in a single scoped SQL pass
	// instead of paginating entire Invoice/Payment/PurchaseOrder/Customer tables in Go.
	AggregateFinanceMetrics(ctx context.Context, tenantID, companyID string) (*FinanceMetricsSnapshot, error)
	// AggregateInvoiceMetrics returns invoice list KPIs. invoiceType is sales,
	// purchase, or empty for every type.
	AggregateInvoiceMetrics(ctx context.Context, tenantID, companyID, invoiceType string) (*financetypes.InvoiceListMetricsSnapshot, error)
}
