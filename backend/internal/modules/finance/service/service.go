package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Service defines the finance-module contract for double-entry accounting
// operations: invoice/payment/expense journal creation, account reconciliation,
// supplier balance recalculation, three-way matching, and financial metrics.
type Service interface {
	crud.Service
	// BaseCurrencyRate converts a document currency to the company base
	// currency (purchasing and receiving value foreign receipts with it).
	plugincaps.BaseCurrencyRater
	// NameInvoiceUnits puts units named after issue on an invoice's lines.
	plugincaps.InvoiceUnitsPort
	// Money customers pay before the sale, held for the order it is for.
	plugincaps.OrderDepositsPort
	Journals() crud.Service
	Accounts() crud.Service
	Invoices() crud.Service
	Payments() crud.Service
	Budgets() crud.Service
	Currencies() crud.Service
	ExchangeRates() crud.Service
	BankRules() crud.Service
	WithholdingTypes() crud.Service
	FiscalPeriods() crud.Service

	ProcessInvoiceAccounting(ctx context.Context, req types.ProcessInvoiceAccountingRequest) (*types.AccountingResponse, error)
	ProcessPaymentAccounting(ctx context.Context, req types.ProcessPaymentAccountingRequest) (*types.AccountingResponse, error)
	VoidPaymentAccounting(ctx context.Context, req types.VoidPaymentAccountingRequest) (*types.AccountingResponse, error)
	CreateJournalEntry(ctx context.Context, req types.CreateJournalEntryRequest) (*types.AccountingResponse, error)
	ProcessExpenseAccounting(
		ctx context.Context,
		req types.ProcessExpenseAccountingRequest,
	) (*types.ProcessExpenseAccountingResponse, error)
	GetFinanceMetrics(ctx context.Context, req types.GetFinanceMetricsRequest) (*types.GetFinanceMetricsResponse, error)
	GetInvoiceMetrics(ctx context.Context, req types.InvoiceListMetricsRequest) (*types.InvoiceListMetricsSnapshot, error)
	RevalueForeignCurrency(ctx context.Context, req types.FXRevaluationRequest) (*types.FXRevaluationResult, error)
	// Bank reconciliation.
	ImportBankStatement(ctx context.Context, req types.ImportBankStatementRequest) (*types.ImportBankStatementResult, error)
	GetBankReconciliation(ctx context.Context, req types.BankReconciliationRequest) (*types.BankReconciliation, error)
	MatchBankStatementLine(ctx context.Context, req types.MatchBankStatementLineRequest) (*types.BankStatementLine, error)
	MatchBankStatementLines(ctx context.Context, req types.MatchBankStatementLinesRequest) (*types.BankStatementLine, error)
	UnmatchBankStatementLine(ctx context.Context, req types.UnmatchBankStatementLineRequest) (*types.BankStatementLine, error)
	RemoveBankStatementLines(ctx context.Context, req types.RemoveBankStatementLinesRequest) (*types.RemoveBankStatementLinesResult, error)
	// A statement signed off against the books, and taken back.
	GetBankSignOff(ctx context.Context, req types.BankSignOffRequest) (*types.BankSignOffPreview, error)
	CompleteBankSignOff(ctx context.Context, req types.BankSignOffRequest) (*types.BankSignOff, error)
	ReopenBankSignOff(ctx context.Context, req types.ReopenBankSignOffRequest) (*types.BankSignOff, error)
	// Card sales waiting for the processor, and the payouts that settle them.
	GetUnsettledCardSales(ctx context.Context, req types.UnsettledCardSalesRequest) (*types.UnsettledCardSales, error)
	SettleCardClearing(ctx context.Context, req types.SettleCardClearingRequest) (*types.FundTransfer, error)
	// Invoices and payments between the companies of one workspace.
	IntercompanyService
	EInvoiceService
	// Transfers between the company's own accounts.
	TransferFunds(ctx context.Context, req types.TransferFundsRequest) (*types.FundTransfer, error)
	VoidFundTransfer(ctx context.Context, req types.VoidFundTransferRequest) (*types.FundTransfer, error)
	// The receivables and payables subledger.
	ApplyCreditNote(ctx context.Context, req types.ApplyCreditNoteRequest) (*types.AllocationResponse, error)
	AllocatePayment(ctx context.Context, req types.AllocatePaymentRequest) (*types.AllocationResponse, error)
	AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]types.InvoiceSettlement, float64, error)
	ApplyPaymentToOpenInvoices(ctx context.Context, req types.ApplyPaymentToOpenInvoicesRequest) (*types.ApplyPaymentToOpenInvoicesResponse, error)
	CustomerStatement(ctx context.Context, customerID, from, to string) (*plugincaps.FinanceCustomerStatement, error)
	CreditReturnToAccount(ctx context.Context, customerID, invoiceID, returnID, currency string, amount float64) (float64, error)
	RefreshCustomerBalance(ctx context.Context, customerID string, enforceCreditLimit bool) (float64, error)
	GetSubledgerReconciliation(ctx context.Context, req types.SubledgerReconciliationRequest) (*types.SubledgerReconciliation, error)
	GetOpenItems(ctx context.Context, req types.GetOpenItemsRequest) (*types.GetOpenItemsResponse, error)
	// Refunds of credit balances: a customer's credit paid back to them, a
	// supplier's debit balance paid back by them.
	GetRefundableCredit(ctx context.Context, req types.GetRefundableCreditRequest) (*types.RefundableCredit, error)
	RefundCredit(ctx context.Context, req types.RefundCreditRequest) (*types.RefundCreditResponse, error)

	SubmitExpenseForApproval(ctx context.Context, req types.SubmitExpenseForApprovalRequest) (map[string]any, error)
	ApproveExpense(ctx context.Context, req types.ApproveExpenseRequest) (map[string]any, error)
	RejectExpense(ctx context.Context, req types.RejectExpenseRequest) (map[string]any, error)
	CancelExpense(ctx context.Context, req types.CancelExpenseRequest) (map[string]any, error)
	ReimburseExpense(ctx context.Context, req types.ReimburseExpenseRequest) (map[string]any, error)
	ExchangeRate(ctx context.Context, from, to string, date time.Time) (float64, error)
	ConvertCurrency(ctx context.Context, amount float64, from, to string) (converted, rate float64, err error)
	RecordPettyCashExpense(ctx context.Context, req types.RecordPettyCashExpenseRequest) (map[string]any, error)
	CreateSupplierCreditNote(ctx context.Context, req types.SupplierCreditNoteRequest) (*types.SupplierCreditNoteResult, error)
	PreviewSupplierCreditNote(ctx context.Context, req types.PreviewSupplierCreditNoteRequest) (*types.SupplierCreditPreview, error)
	RecordPaidExpense(ctx context.Context, req types.RecordPaidExpenseRequest) (map[string]any, error)
	PostJournal(ctx context.Context, req types.PostJournalRequest) (*types.AccountingResponse, error)
	CloseFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error)
	ReopenFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error)
	LockFiscalPeriod(ctx context.Context, req types.FiscalPeriodRequest) (map[string]any, error)
	ReverseJournal(ctx context.Context, req types.ReverseJournalRequest) (*types.AccountingResponse, error)
	// SetJournalRecurrence repeats a manual journal; SetJournalReversalDate has it reverse itself on a day.
	SetJournalRecurrence(ctx context.Context, req types.SetJournalRecurrenceRequest) (*types.JournalScheduleView, error)
	StopJournalRecurrence(ctx context.Context, req types.StopJournalRecurrenceRequest) (*types.JournalScheduleView, error)
	SetJournalReversalDate(ctx context.Context, req types.SetJournalReversalDateRequest) (*types.JournalScheduleView, error)
	GetJournalSchedules(ctx context.Context, _ struct{}) (*types.JournalSchedules, error)
	AnnounceScheduledCopy(ctx context.Context, journalID string) error
	ScheduledCopiesFailed(ctx context.Context, j types.ScheduledJournal, err error) error
	PostScheduledCopy(ctx context.Context, j types.ScheduledJournal) (bool, error)
	ReverseScheduledJournal(ctx context.Context, j types.ScheduledJournal) (bool, error)
	SeedChartOfAccounts(ctx context.Context, req types.SeedChartOfAccountsRequest) (*types.SeedChartOfAccountsResponse, error)
	LoadStandardChart(ctx context.Context, tenantID, companyID string) (*types.SeedChartOfAccountsResponse, error)
	// PostingAccount resolves a posting symbol to the company's account.
	PostingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error)
	PostingAccounts(ctx context.Context, tenantID, companyID string, refs []string) (map[string]string, error)
	GetPostingAccounts(ctx context.Context, payload map[string]any) (map[string]any, error)
	// Which warehouses and tills are booked to which cost center.
	GetCostCenterDefaults(ctx context.Context, _ struct{}) (*types.CostCenterDefaults, error)
	SetCostCenterDefault(ctx context.Context, req types.CostCenterDefault) (*types.CostCenterDefaults, error)
	SetPostingAccount(ctx context.Context, req types.SetPostingAccountRequest) (map[string]any, error)
	// Tax returns: filing settles the tax a return declares, payments and
	// refunds clear what is due (reports generates the returns).
	SubmitTaxReport(ctx context.Context, req types.TaxReportRequest) (map[string]any, error)
	ApproveTaxReport(ctx context.Context, req types.TaxReportRequest) (map[string]any, error)
	ReopenTaxReport(ctx context.Context, req types.ReopenTaxReportRequest) (map[string]any, error)
	PayTaxReturn(ctx context.Context, req types.PayTaxReturnRequest) (*types.TaxPaymentResult, error)
	ReverseTaxPayment(ctx context.Context, req types.ReverseTaxPaymentRequest) (*types.TaxPaymentResult, error)
	GetPaymentWithholding(ctx context.Context, req types.PaymentWithholdingRequest) (*types.PaymentWithholding, error)
	RecordWithholdingCertificate(ctx context.Context, req types.WithholdingCertificateRequest) (map[string]any, error)
	GetWithholdingReport(ctx context.Context, req types.WithholdingReportRequest) (*types.WithholdingReport, error)
	// Reminders emailed to late payers, by hand or by themselves, and what the
	// customer answered.
	PreviewCollectionNotice(ctx context.Context, req types.CollectionNoticeRequest) (*types.CollectionNoticeDraft, error)
	SendCollectionNotice(ctx context.Context, req types.CollectionNoticeRequest) (*types.CollectionNotice, error)
	LogCollectionContact(ctx context.Context, req types.CollectionContactRequest) (*types.CollectionHistory, error)
	GetCollectionHistory(ctx context.Context, req types.CollectionHistoryRequest) (*types.CollectionHistory, error)
	CollectionActivity(ctx context.Context, tenantID, companyID string, customerIDs []string) (map[string]plugincaps.CollectionActivity, error)
	SendDueReminders(ctx context.Context, tenantID, companyID string, now time.Time) (int, error)
	// What a company brings in from its old books: prepared in a draft, then
	// posted or taken back as one.
	GetOpeningBalances(ctx context.Context, _ struct{}) (*types.OpeningBalances, error)
	SaveOpeningBalances(ctx context.Context, req types.SaveOpeningBalancesRequest) (*types.OpeningBalances, error)
	DiscardOpeningBalances(ctx context.Context, req types.DiscardOpeningBalancesRequest) (*types.OpeningBalances, error)
	PostOpeningBalances(ctx context.Context, req types.PostOpeningBalancesRequest) (*types.OpeningBalances, error)
	ReverseOpeningBalances(ctx context.Context, req types.ReverseOpeningBalancesRequest) (*types.OpeningBalances, error)
	// Revenue spread over a service period: the recognition job's run for
	// one company, and a schedule read.
	RecognizeDueRevenue(ctx context.Context, tenantID, companyID string, now time.Time) (int, error)
	GetRevenueSchedule(ctx context.Context, req types.GetRevenueScheduleRequest) (*types.RevenueSchedule, error)
}
