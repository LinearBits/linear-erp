package repomock

import (
	"context"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

type NoOp struct{}

func (r NoOp) InsertBankStatementLines(_ context.Context, _, _ string, lines []financetypes.BankStatementLine) (int, error) {
	return len(lines), nil
}

func (r NoOp) BankStatementLines(_ context.Context, _, _, _ string, _, _ time.Time) ([]financetypes.BankStatementLine, error) {
	return nil, nil
}

func (r NoOp) LockBankStatementLine(_ context.Context, _, _, _ string) (*financetypes.BankStatementLine, error) {
	return nil, nil
}

func (r NoOp) ClearBankStatementMatchesOfJournal(context.Context, string, string, string) error {
	return nil
}

func (r NoOp) SetBankStatementMatch(_ context.Context, _, _, _, _, _ string) error {
	return nil
}

func (r NoOp) BankLedgerLines(_ context.Context, _, _, _ string, _, _ time.Time) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (r NoOp) BankLedgerLine(_ context.Context, _, _, _, _ string) (*financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (r NoOp) CompanyBaseCurrency(_ context.Context, _, _ string) (string, error) {
	return "", nil
}

func (r NoOp) LatestExchangeRate(_ context.Context, _, _, _, _ string, _ time.Time) (float64, time.Time, bool, error) {
	return 0, time.Time{}, false, nil
}

func (r NoOp) CreateJournal(_ context.Context, _ *financetypes.Journal) error {
	return nil
}

func (r NoOp) CreateJournalWithEntries(
	_ context.Context,
	_ *financetypes.Journal,
	_ []financetypes.TransactionLedger,
) error {
	return nil
}

func (r NoOp) LockFiscalPeriods(_ context.Context, _, _ string) error {
	return nil
}

func (r NoOp) LockFiscalPeriodsForTransition(_ context.Context, _, _ string) error {
	return nil
}

func (r NoOp) PostDraftJournal(
	_ context.Context,
	_ *financetypes.Journal,
	_ []financetypes.TransactionLedger,
) error {
	return nil
}

func (r NoOp) GetPaymentByID(
	ctx context.Context,
	tenantID, companyID, paymentID string,
) (*financetypes.Payment, error) {
	return nil, nil
}

func (r NoOp) UpdatePaymentStatus(
	ctx context.Context,
	tenantID, companyID, paymentID, status, reason string,
	voided bool,
	voidedByID string,
) error {
	return nil
}

func (r NoOp) GetAccountBalance(
	_ context.Context,
	_, _, _ string,
) (*financerepo.AccountBalance, error) {
	return nil, nil
}

func (r NoOp) GetAccountBalancesByLedger(_ context.Context, _, _ string) (map[string]float64, error) {
	return nil, nil
}

func (r NoOp) PostingAccount(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (r NoOp) ActivePostingAccounts(context.Context, string, string, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (r NoOp) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	return map[string]string{}, nil
}

func (r NoOp) SetPostingAccount(context.Context, string, string, string, string, string) error {
	return nil
}

func (r NoOp) CreateInvoiceAllocation(context.Context, *financetypes.InvoiceAllocation) error {
	return nil
}

func (r NoOp) VoidInvoiceAllocations(context.Context, string, string, string, string) ([]financetypes.InvoiceAllocation, error) {
	return nil, nil
}

func (r NoOp) InvoiceAllocationsFrom(context.Context, string, string, string, string) ([]financetypes.InvoiceAllocation, error) {
	return nil, nil
}

func (r NoOp) ReceivableBalance(context.Context, string, string, string) (float64, error) {
	return 0, nil
}

func (r NoOp) PayableBalance(context.Context, string, string, string) (float64, error) {
	return 0, nil
}

func (r NoOp) ControlAccountBalanceAsOf(context.Context, string, string, string, time.Time) (float64, error) {
	return 0, nil
}

func (r NoOp) ControlAccountRevaluationAsOf(context.Context, string, string, string, time.Time) (float64, error) {
	return 0, nil
}

func (r NoOp) AggregateLedgers(_ context.Context, _, _, _, _ string) ([]financerepo.LedgerAggregateRow, error) {
	return nil, nil
}

func (r NoOp) AggregateLedgerSources(context.Context, string, string, string, string, []string) ([]financerepo.LedgerSourceRow, error) {
	return nil, nil
}

func (r NoOp) AggregateFinanceMetrics(_ context.Context, _, _ string) (*financerepo.FinanceMetricsSnapshot, error) {
	return nil, nil
}

func (r NoOp) AggregateInvoiceMetrics(_ context.Context, _, _, _ string) (*financetypes.InvoiceListMetricsSnapshot, error) {
	return &financetypes.InvoiceListMetricsSnapshot{}, nil
}

func (r NoOp) GetJournalByDedupeKey(_ context.Context, _, _, _ string) (*financetypes.Journal, error) {
	return nil, nil
}

func (r NoOp) OpeningStockBooked(context.Context, string, string, string, []string) (map[string]float64, error) {
	return nil, nil
}

func (r NoOp) JournalsDatedThrough(context.Context, string, string, string, time.Time) (int, error) {
	return 0, nil
}

func (r NoOp) OpenItems(context.Context, string, string, string, time.Time) ([]financetypes.OpenItemRow, error) {
	return nil, nil
}

func (r NoOp) PartyOpenItems(context.Context, string, string, string, string, time.Time) ([]financetypes.OpenItemRow, error) {
	return nil, nil
}

func (r NoOp) UnappliedDisbursementIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r NoOp) UnappliedReceiptIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r NoOp) CustomerStatementReturnIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r NoOp) CustomerStatementLines(context.Context, string, string, string, time.Time, time.Time, string, map[string]string) ([]financetypes.StatementMove, error) {
	return nil, nil
}

func (r NoOp) CreateCreditRefundAllocation(context.Context, *financetypes.CreditRefundAllocation) error {
	return nil
}

func (r NoOp) CreditRefundAllocationsFrom(context.Context, string, string, string, string) ([]financetypes.CreditRefundAllocation, error) {
	return nil, nil
}

func (r NoOp) CreditRefundAllocationsOf(context.Context, string, string, string) ([]financetypes.CreditRefundAllocation, error) {
	return nil, nil
}

func (r NoOp) VoidCreditRefundAllocations(context.Context, string, string, string) ([]financetypes.CreditRefundAllocation, error) {
	return nil, nil
}

func (r NoOp) RefundablePaymentIDs(context.Context, string, string, string, string) ([]string, error) {
	return nil, nil
}
