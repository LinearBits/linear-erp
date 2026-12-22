// Package repomock is the in-memory finance repository for tests, built on
// testutil.MockEntityRepository.
package repomock

import (
	"context"
	"fmt"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// New returns the mock repository backed by m.
func New(m *testutil.MockEntityRepository) *Repository {
	return &Repository{MockEntityRepository: m}
}

type Repository struct {
	*testutil.MockEntityRepository
	postingAccounts map[string]string
	allocations     []mockAllocation
	refunds         []mockCreditRefund
}

// Bank reconciliation: nothing imported, nothing to match.
func (r *Repository) InsertBankStatementLines(ctx context.Context, tid, cid string, lines []financetypes.BankStatementLine) (int, error) {
	return NoOp{}.InsertBankStatementLines(ctx, tid, cid, lines)
}

func (r *Repository) BankStatementLines(context.Context, string, string, string, time.Time, time.Time) ([]financetypes.BankStatementLine, error) {
	return nil, nil
}

func (r *Repository) LockBankStatementLine(context.Context, string, string, string) (*financetypes.BankStatementLine, error) {
	return nil, nil
}

func (r *Repository) ClearBankStatementMatchesOfJournal(context.Context, string, string, string) error {
	return nil
}

func (r *Repository) SetBankStatementMatch(context.Context, string, string, string, string, string) error {
	return nil
}

func (r *Repository) BankLedgerLines(context.Context, string, string, string, time.Time, time.Time) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (r *Repository) BankLedgerLine(context.Context, string, string, string, string) (*financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (r *Repository) CompanyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error) {
	return testutil.CompanyBaseCurrencyFromRows(ctx, r.MockEntityRepository, tenantID, companyID)
}

func (r *Repository) LatestExchangeRate(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	return testutil.LatestExchangeRateFromRows(ctx, r.MockEntityRepository, tenantID, companyID, from, to, date)
}

type mockAllocation struct {
	financetypes.InvoiceAllocation
	voided bool
}

func (r *Repository) Invoices() store.Repository[financetypes.Invoice] {
	return testutil.NewMockGenericRepository[financetypes.Invoice](r.MockEntityRepository, "Invoice")
}

func (r *Repository) Journals() store.Repository[financetypes.Journal] {
	return testutil.NewMockGenericRepository[financetypes.Journal](r.MockEntityRepository, "JournalEntry")
}

func (r *Repository) Accounts() store.Repository[financetypes.ChartOfAccounts] {
	return testutil.NewMockGenericRepository[financetypes.ChartOfAccounts](r.MockEntityRepository, "Account")
}

func (r *Repository) Payments() store.Repository[financetypes.Payment] {
	return testutil.NewMockGenericRepository[financetypes.Payment](r.MockEntityRepository, "Payment")
}

func (r *Repository) Sum(
	ctx context.Context,
	tid, cid, fld string,
	f []store.FilterOption,
) (float64, error) {
	return 0, nil
}

func (r *Repository) CreateJournal(ctx context.Context, j *financetypes.Journal) error {
	return r.Journals().Create(ctx, j)
}

func (r *Repository) CreateJournalWithEntries(
	ctx context.Context,
	j *financetypes.Journal,
	e []financetypes.TransactionLedger,
) error {
	if err := r.CreateJournal(ctx, j); err != nil {
		return err
	}
	repo := testutil.NewMockGenericRepository[financetypes.TransactionLedger](r.MockEntityRepository, "TransactionLedger")
	return repo.BulkCreate(ctx, e)
}

// LockFiscalPeriods is a no-op: the mock has no concurrent transactions.
func (r *Repository) LockFiscalPeriods(_ context.Context, _, _ string) error { return nil }

func (r *Repository) LockFiscalPeriodsForTransition(_ context.Context, _, _ string) error {
	return nil
}

// PostDraftJournal stamps a draft posted (numbered JRN-<id>) and writes its lines.
func (r *Repository) PostDraftJournal(
	ctx context.Context,
	j *financetypes.Journal,
	e []financetypes.TransactionLedger,
) error {
	j.JournalNumber = "JRN-" + j.ID
	if _, err := r.MockEntityRepository.Update(ctx, "JournalEntry", j.ID, map[string]any{
		"status": "posted", "journal_number": j.JournalNumber,
		"total_debit": j.TotalDebit, "total_credit": j.TotalCredit,
	}); err != nil {
		return err
	}
	repo := testutil.NewMockGenericRepository[financetypes.TransactionLedger](r.MockEntityRepository, "TransactionLedger")
	return repo.BulkCreate(ctx, e)
}

func (r *Repository) GetJournalByDedupeKey(ctx context.Context, tid, cid, key string) (*financetypes.Journal, error) {
	res, err := r.Journals().List(ctx, tid, cid, store.QueryOptions{
		Filters: []store.FilterOption{
			{Field: "dedupe_key", Op: "eq", Value: key},
		},
		Pagination: store.Pagination{Limit: 1},
	})
	if err != nil || len(res.Items) == 0 {
		return nil, err
	}
	return &res.Items[0], nil
}

func (r *Repository) GetPaymentByID(ctx context.Context, tid, cid, id string) (*financetypes.Payment, error) {
	return r.Payments().GetByID(ctx, tid, cid, id)
}

func (r *Repository) UpdatePaymentStatus(
	ctx context.Context,
	tid, cid, id, status, reason string,
	voided bool,
	voidedByID string,
) error {
	p, err := r.Payments().GetByID(ctx, tid, cid, id)
	if err != nil || p == nil {
		return err
	}
	p.Status = status
	now := time.Now()
	p.VoidedAt = &now
	p.VoidReason = reason
	p.VoidedByID = voidedByID
	return r.Payments().Update(ctx, p)
}

func (r *Repository) GetAccountBalance(
	ctx context.Context,
	tid, cid, id string,
) (*financerepo.AccountBalance, error) {
	return nil, nil
}

func (r *Repository) GetAccountBalancesByLedger(
	ctx context.Context,
	tid, cid string,
) (map[string]float64, error) {
	return nil, nil
}

// PostingAccount maps a symbol to the first account whose subtype is the
// symbol, unless SetPostingAccount set it.
func (r *Repository) PostingAccount(ctx context.Context, tid, cid, symbol string) (string, error) {
	if id := r.postingAccounts[symbol]; id != "" {
		return id, nil
	}
	res, err := r.Accounts().List(ctx, tid, cid, store.QueryOptions{
		Filters: []store.FilterOption{{Field: "account_subtype", Op: "eq", Value: symbol}},
	})
	if err != nil || len(res.Items) == 0 {
		return "", err
	}
	return res.Items[0].ID, nil
}

func (r *Repository) ActivePostingAccounts(ctx context.Context, tid, cid string, symbols []string) (map[string]string, error) {
	out := map[string]string{}
	for _, symbol := range symbols {
		id, err := r.PostingAccount(ctx, tid, cid, symbol)
		if err != nil {
			return nil, err
		}
		if id != "" {
			out[symbol] = id
		}
	}
	return out, nil
}

func (r *Repository) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range r.postingAccounts {
		out[k] = v
	}
	return out, nil
}

func (r *Repository) SetPostingAccount(_ context.Context, _, _, symbol, accountID, _ string) error {
	if r.postingAccounts == nil {
		r.postingAccounts = map[string]string{}
	}
	r.postingAccounts[symbol] = accountID
	return nil
}

func (r *Repository) CreateInvoiceAllocation(_ context.Context, a *financetypes.InvoiceAllocation) error {
	a.ID = fmt.Sprintf("alloc-%d", len(r.allocations)+1)
	r.allocations = append(r.allocations, mockAllocation{InvoiceAllocation: *a})
	return nil
}

func (r *Repository) VoidInvoiceAllocations(_ context.Context, _, _, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error) {
	var out []financetypes.InvoiceAllocation
	for i := range r.allocations {
		a := &r.allocations[i]
		if !a.voided && a.SourceType == sourceType && a.SourceID == sourceID {
			a.voided = true
			out = append(out, a.InvoiceAllocation)
		}
	}
	return out, nil
}

func (r *Repository) InvoiceAllocationsFrom(_ context.Context, _, _, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error) {
	var out []financetypes.InvoiceAllocation
	for _, a := range r.allocations {
		if !a.voided && a.SourceType == sourceType && a.SourceID == sourceID {
			out = append(out, a.InvoiceAllocation)
		}
	}
	return out, nil
}

func (r *Repository) ReceivableBalance(ctx context.Context, _, _, customerID string) (float64, error) {
	return r.mockPartyBalance(ctx, "customer_id", customerID, financetypes.ReceivablePaymentTypes, "credit_note", "sales"), nil
}

func (r *Repository) PayableBalance(ctx context.Context, _, _, supplierID string) (float64, error) {
	return r.mockPartyBalance(ctx, "supplier_id", supplierID, financetypes.PayablePaymentTypes, "purchase_credit_note", "purchase"), nil
}

func (r *Repository) mockPartyBalance(ctx context.Context, partyField, partyID string, paymentTypes []string, creditType, debitType string) float64 {
	var total float64
	invoices, _, _ := r.MockEntityRepository.List(ctx, "Invoice", map[string]any{}, 10000, 0)
	for _, inv := range invoices {
		typ := fmt.Sprint(inv["invoice_type"])
		if typ == "" || typ == "<nil>" {
			typ = "sales"
		}
		if (typ != creditType && typ != debitType) || (partyID != "" && fmt.Sprint(inv[partyField]) != partyID) {
			continue
		}
		switch fmt.Sprint(inv["status"]) {
		case "draft", "cancelled", "canceled", "voided", "void":
			continue
		}
		v := toMockFloat(inv["balance_due"])
		if typ == creditType {
			v = -v
		}
		total += v
	}
	payments, _, _ := r.MockEntityRepository.List(ctx, "Payment", map[string]any{}, 10000, 0)
	for _, p := range payments {
		if partyID != "" && fmt.Sprint(p[partyField]) != partyID || fmt.Sprint(p["status"]) != "completed" || p["voided_at"] != nil {
			continue
		}
		matched := false
		for _, t := range paymentTypes {
			matched = matched || fmt.Sprint(p["payment_type"]) == t
		}
		if !matched {
			continue
		}
		open := toMockFloat(p["amount"]) - r.refundedFrom(financetypes.AllocationPayment, fmt.Sprint(p["id"]))
		for _, a := range r.allocations {
			if !a.voided && a.SourceType == financetypes.AllocationPayment && a.SourceID == fmt.Sprint(p["id"]) {
				open -= a.Amount
			}
		}
		total -= open
	}
	return total
}

func toMockFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

func (r *Repository) ControlAccountBalanceAsOf(context.Context, string, string, string, time.Time) (float64, error) {
	return 0, nil
}

func (r *Repository) ControlAccountRevaluationAsOf(context.Context, string, string, string, time.Time) (float64, error) {
	return 0, nil
}

func (r *Repository) AggregateLedgers(_ context.Context, _, _, _, _ string) ([]financerepo.LedgerAggregateRow, error) {
	return nil, nil
}

func (r *Repository) AggregateLedgerSources(context.Context, string, string, string, string, []string) ([]financerepo.LedgerSourceRow, error) {
	return nil, nil
}

func (r *Repository) AggregateFinanceMetrics(_ context.Context, _, _ string) (*financerepo.FinanceMetricsSnapshot, error) {
	return nil, nil
}

func (r *Repository) AggregateInvoiceMetrics(_ context.Context, _, _, _ string) (*financetypes.InvoiceListMetricsSnapshot, error) {
	return &financetypes.InvoiceListMetricsSnapshot{}, nil
}

func (r *Repository) OpeningStockBooked(context.Context, string, string, string, []string) (map[string]float64, error) {
	return nil, nil
}

func (r *Repository) JournalsDatedThrough(context.Context, string, string, string, time.Time) (int, error) {
	return 0, nil
}

func (r *Repository) OpenItems(context.Context, string, string, string, time.Time) ([]financetypes.OpenItemRow, error) {
	return nil, nil
}

func (r *Repository) PartyOpenItems(context.Context, string, string, string, string, time.Time) ([]financetypes.OpenItemRow, error) {
	return nil, nil
}

func (r *Repository) UnappliedDisbursementIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r *Repository) UnappliedReceiptIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r *Repository) CustomerStatementReturnIDs(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (r *Repository) CustomerStatementLines(context.Context, string, string, string, time.Time, time.Time, string, map[string]string) ([]financetypes.StatementMove, error) {
	return nil, nil
}
