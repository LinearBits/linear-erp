package finance

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type mockFinanceService struct {
	service.Service
}

func (m *mockFinanceService) NameInvoiceUnits(context.Context, string, string, string, []plugincaps.InvoiceLineUnits) error {
	return nil
}

func (m *mockFinanceService) BaseCurrencyRate(context.Context, plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	return plugincaps.BaseCurrencyRate{Rate: 1}, nil
}

func (m *mockFinanceService) Journals() crud.Service         { return m }
func (m *mockFinanceService) Accounts() crud.Service         { return m }
func (m *mockFinanceService) Invoices() crud.Service         { return m }
func (m *mockFinanceService) Payments() crud.Service         { return m }
func (m *mockFinanceService) Budgets() crud.Service          { return m }
func (m *mockFinanceService) Currencies() crud.Service       { return m }
func (m *mockFinanceService) ExchangeRates() crud.Service    { return m }
func (m *mockFinanceService) BankRules() crud.Service        { return m }
func (m *mockFinanceService) WithholdingTypes() crud.Service { return m }
func (m *mockFinanceService) FiscalPeriods() crud.Service    { return m }

func (m *mockFinanceService) ProcessInvoiceAccounting(ctx context.Context, req financetypes.ProcessInvoiceAccountingRequest) (*financetypes.AccountingResponse, error) {
	return &financetypes.AccountingResponse{}, nil
}
func (m *mockFinanceService) ProcessPaymentAccounting(ctx context.Context, req financetypes.ProcessPaymentAccountingRequest) (*financetypes.AccountingResponse, error) {
	return &financetypes.AccountingResponse{}, nil
}
func (m *mockFinanceService) VoidPaymentAccounting(ctx context.Context, req financetypes.VoidPaymentAccountingRequest) (*financetypes.AccountingResponse, error) {
	return &financetypes.AccountingResponse{}, nil
}
func (m *mockFinanceService) CreateJournalEntry(ctx context.Context, req financetypes.CreateJournalEntryRequest) (*financetypes.AccountingResponse, error) {
	return &financetypes.AccountingResponse{}, nil
}
func (m *mockFinanceService) ProcessExpenseAccounting(ctx context.Context, req financetypes.ProcessExpenseAccountingRequest) (*financetypes.ProcessExpenseAccountingResponse, error) {
	return &financetypes.ProcessExpenseAccountingResponse{}, nil
}
func (m *mockFinanceService) RevalueForeignCurrency(context.Context, financetypes.FXRevaluationRequest) (*financetypes.FXRevaluationResult, error) {
	return nil, nil
}

func (m *mockFinanceService) GetFinanceMetrics(ctx context.Context, req financetypes.GetFinanceMetricsRequest) (*financetypes.GetFinanceMetricsResponse, error) {
	return &financetypes.GetFinanceMetricsResponse{}, nil
}
func (m *mockFinanceService) GetInvoiceMetrics(ctx context.Context, req financetypes.InvoiceListMetricsRequest) (*financetypes.InvoiceListMetricsSnapshot, error) {
	return &financetypes.InvoiceListMetricsSnapshot{}, nil
}
func (m *mockFinanceService) ApplyCreditNote(context.Context, financetypes.ApplyCreditNoteRequest) (*financetypes.AllocationResponse, error) {
	return &financetypes.AllocationResponse{}, nil
}
func (m *mockFinanceService) AllocatePayment(context.Context, financetypes.AllocatePaymentRequest) (*financetypes.AllocationResponse, error) {
	return &financetypes.AllocationResponse{}, nil
}
func (m *mockFinanceService) AllocatePaymentToOpenInvoices(context.Context, string) ([]financetypes.InvoiceSettlement, float64, error) {
	return nil, 0, nil
}
func (m *mockFinanceService) CreditReturnToAccount(context.Context, string, string, string, string, float64) (float64, error) {
	return 0, nil
}
func (m *mockFinanceService) RefreshCustomerBalance(context.Context, string, bool) (float64, error) {
	return 0, nil
}
func (m *mockFinanceService) CustomerStatement(context.Context, string, string, string) (*plugincaps.FinanceCustomerStatement, error) {
	return nil, nil
}
func (m *mockFinanceService) ApplyPaymentToOpenInvoices(context.Context, financetypes.ApplyPaymentToOpenInvoicesRequest) (*financetypes.ApplyPaymentToOpenInvoicesResponse, error) {
	return &financetypes.ApplyPaymentToOpenInvoicesResponse{}, nil
}
func (m *mockFinanceService) TransferFunds(context.Context, financetypes.TransferFundsRequest) (*financetypes.FundTransfer, error) {
	return nil, nil
}
func (m *mockFinanceService) MatchBankStatementLines(context.Context, financetypes.MatchBankStatementLinesRequest) (*financetypes.BankStatementLine, error) {
	return &financetypes.BankStatementLine{}, nil
}
func (m *mockFinanceService) RemoveBankStatementLines(context.Context, financetypes.RemoveBankStatementLinesRequest) (*financetypes.RemoveBankStatementLinesResult, error) {
	return &financetypes.RemoveBankStatementLinesResult{}, nil
}
func (m *mockFinanceService) GetBankSignOff(context.Context, financetypes.BankSignOffRequest) (*financetypes.BankSignOffPreview, error) {
	return &financetypes.BankSignOffPreview{}, nil
}
func (m *mockFinanceService) CompleteBankSignOff(context.Context, financetypes.BankSignOffRequest) (*financetypes.BankSignOff, error) {
	return &financetypes.BankSignOff{}, nil
}
func (m *mockFinanceService) ReopenBankSignOff(context.Context, financetypes.ReopenBankSignOffRequest) (*financetypes.BankSignOff, error) {
	return &financetypes.BankSignOff{}, nil
}
func (m *mockFinanceService) GetUnsettledCardSales(context.Context, financetypes.UnsettledCardSalesRequest) (*financetypes.UnsettledCardSales, error) {
	return &financetypes.UnsettledCardSales{}, nil
}
func (m *mockFinanceService) SettleCardClearing(context.Context, financetypes.SettleCardClearingRequest) (*financetypes.FundTransfer, error) {
	return &financetypes.FundTransfer{}, nil
}
func (m *mockFinanceService) VoidFundTransfer(context.Context, financetypes.VoidFundTransferRequest) (*financetypes.FundTransfer, error) {
	return nil, nil
}
func (m *mockFinanceService) ImportBankStatement(context.Context, financetypes.ImportBankStatementRequest) (*financetypes.ImportBankStatementResult, error) {
	return nil, nil
}

func (m *mockFinanceService) GetBankReconciliation(context.Context, financetypes.BankReconciliationRequest) (*financetypes.BankReconciliation, error) {
	return nil, nil
}

func (m *mockFinanceService) MatchBankStatementLine(context.Context, types.MatchBankStatementLineRequest) (*financetypes.BankStatementLine, error) {
	return nil, nil
}

func (m *mockFinanceService) UnmatchBankStatementLine(context.Context, types.UnmatchBankStatementLineRequest) (*financetypes.BankStatementLine, error) {
	return nil, nil
}

func (m *mockFinanceService) GetOpenItems(context.Context, financetypes.GetOpenItemsRequest) (*financetypes.GetOpenItemsResponse, error) {
	return &financetypes.GetOpenItemsResponse{}, nil
}
func (m *mockFinanceService) GetRefundableCredit(context.Context, financetypes.GetRefundableCreditRequest) (*financetypes.RefundableCredit, error) {
	return &financetypes.RefundableCredit{}, nil
}
func (m *mockFinanceService) RefundCredit(context.Context, financetypes.RefundCreditRequest) (*financetypes.RefundCreditResponse, error) {
	return &financetypes.RefundCreditResponse{}, nil
}
func (m *mockFinanceService) GetSubledgerReconciliation(context.Context, financetypes.SubledgerReconciliationRequest) (*financetypes.SubledgerReconciliation, error) {
	return &financetypes.SubledgerReconciliation{}, nil
}
func (m *mockFinanceService) SubmitExpenseForApproval(ctx context.Context, req financetypes.SubmitExpenseForApprovalRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) ApproveExpense(ctx context.Context, req financetypes.ApproveExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) RejectExpense(ctx context.Context, req financetypes.RejectExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) CancelExpense(ctx context.Context, req financetypes.CancelExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) ReimburseExpense(ctx context.Context, req financetypes.ReimburseExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) RecordPettyCashExpense(context.Context, financetypes.RecordPettyCashExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}
func (m *mockFinanceService) CreateSupplierCreditNote(context.Context, financetypes.SupplierCreditNoteRequest) (*financetypes.SupplierCreditNoteResult, error) {
	return nil, nil
}
func (m *mockFinanceService) PreviewSupplierCreditNote(context.Context, financetypes.PreviewSupplierCreditNoteRequest) (*financetypes.SupplierCreditPreview, error) {
	return nil, nil
}
func (m *mockFinanceService) RecordPaidExpense(context.Context, financetypes.RecordPaidExpenseRequest) (map[string]any, error) {
	return map[string]any{}, nil
}

func (m *mockFinanceService) CloseFiscalPeriod(context.Context, financetypes.FiscalPeriodRequest) (map[string]any, error) {
	return nil, nil
}
func (m *mockFinanceService) ReopenFiscalPeriod(context.Context, financetypes.FiscalPeriodRequest) (map[string]any, error) {
	return nil, nil
}
func (m *mockFinanceService) LockFiscalPeriod(context.Context, financetypes.FiscalPeriodRequest) (map[string]any, error) {
	return nil, nil
}
func (m *mockFinanceService) PostJournal(context.Context, financetypes.PostJournalRequest) (*financetypes.AccountingResponse, error) {
	return nil, nil
}
func (m *mockFinanceService) SetJournalRecurrence(context.Context, financetypes.SetJournalRecurrenceRequest) (*financetypes.JournalScheduleView, error) {
	return nil, nil
}

func (m *mockFinanceService) StopJournalRecurrence(context.Context, financetypes.StopJournalRecurrenceRequest) (*financetypes.JournalScheduleView, error) {
	return nil, nil
}

func (m *mockFinanceService) SetJournalReversalDate(context.Context, financetypes.SetJournalReversalDateRequest) (*financetypes.JournalScheduleView, error) {
	return nil, nil
}

func (m *mockFinanceService) GetJournalSchedules(context.Context, struct{}) (*financetypes.JournalSchedules, error) {
	return nil, nil
}

func (m *mockFinanceService) AnnounceScheduledCopy(context.Context, string) error { return nil }

func (m *mockFinanceService) ScheduledCopiesFailed(_ context.Context, _ financetypes.ScheduledJournal, err error) error {
	return err
}

func (m *mockFinanceService) PostScheduledCopy(context.Context, financetypes.ScheduledJournal) (bool, error) {
	return false, nil
}

func (m *mockFinanceService) ReverseScheduledJournal(context.Context, financetypes.ScheduledJournal) (bool, error) {
	return false, nil
}

func (m *mockFinanceService) ReverseJournal(context.Context, financetypes.ReverseJournalRequest) (*financetypes.AccountingResponse, error) {
	return &financetypes.AccountingResponse{Success: true}, nil
}

func (m *mockFinanceService) PostingAccount(context.Context, string, string, string) (string, error) {
	return "", nil
}
func (m *mockFinanceService) PostingAccounts(context.Context, string, string, []string) (map[string]string, error) {
	return nil, nil
}
func (m *mockFinanceService) GetPostingAccounts(context.Context, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (m *mockFinanceService) SetPostingAccount(context.Context, financetypes.SetPostingAccountRequest) (map[string]any, error) {
	return nil, nil
}
func (m *mockFinanceService) SubmitTaxReport(context.Context, financetypes.TaxReportRequest) (map[string]any, error) {
	return nil, nil
}

func (m *mockFinanceService) ApproveTaxReport(context.Context, financetypes.TaxReportRequest) (map[string]any, error) {
	return nil, nil
}

func (m *mockFinanceService) ReopenTaxReport(context.Context, financetypes.ReopenTaxReportRequest) (map[string]any, error) {
	return nil, nil
}

func (m *mockFinanceService) PayTaxReturn(context.Context, financetypes.PayTaxReturnRequest) (*financetypes.TaxPaymentResult, error) {
	return nil, nil
}

func (m *mockFinanceService) ReverseTaxPayment(context.Context, financetypes.ReverseTaxPaymentRequest) (*financetypes.TaxPaymentResult, error) {
	return nil, nil
}

func (m *mockFinanceService) GetOpeningBalances(context.Context, struct{}) (*financetypes.OpeningBalances, error) {
	return nil, nil
}

func (m *mockFinanceService) SaveOpeningBalances(context.Context, financetypes.SaveOpeningBalancesRequest) (*financetypes.OpeningBalances, error) {
	return nil, nil
}

func (m *mockFinanceService) DiscardOpeningBalances(context.Context, financetypes.DiscardOpeningBalancesRequest) (*financetypes.OpeningBalances, error) {
	return nil, nil
}

func (m *mockFinanceService) PostOpeningBalances(context.Context, financetypes.PostOpeningBalancesRequest) (*financetypes.OpeningBalances, error) {
	return nil, nil
}

func (m *mockFinanceService) ReverseOpeningBalances(context.Context, financetypes.ReverseOpeningBalancesRequest) (*financetypes.OpeningBalances, error) {
	return nil, nil
}

func (m *mockFinanceService) RecognizeDueRevenue(context.Context, string, string, time.Time) (int, error) {
	return 0, nil
}
func (m *mockFinanceService) GetRevenueSchedule(context.Context, financetypes.GetRevenueScheduleRequest) (*financetypes.RevenueSchedule, error) {
	return &financetypes.RevenueSchedule{}, nil
}
func (m *mockFinanceService) SeedChartOfAccounts(context.Context, financetypes.SeedChartOfAccountsRequest) (*financetypes.SeedChartOfAccountsResponse, error) {
	return &financetypes.SeedChartOfAccountsResponse{}, nil
}

func (m *mockFinanceService) LoadStandardChart(context.Context, string, string) (*financetypes.SeedChartOfAccountsResponse, error) {
	return &financetypes.SeedChartOfAccountsResponse{}, nil
}

func (m *mockFinanceService) ExchangeRate(context.Context, string, string, time.Time) (float64, error) {
	return 1, nil
}

func (m *mockFinanceService) ConvertCurrency(_ context.Context, amount float64, _, _ string) (float64, float64, error) {
	return amount, 1, nil
}
