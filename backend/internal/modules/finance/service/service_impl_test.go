package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// metricsFinanceRepo answers the metrics' document sums and open items.
type metricsFinanceRepo struct {
	*stubFinanceRepo
	snap  *financerepo.FinanceMetricsSnapshot
	items []types.OpenItemRow
}

func (r *metricsFinanceRepo) AggregateFinanceMetrics(context.Context, string, string) (*financerepo.FinanceMetricsSnapshot, error) {
	return r.snap, nil
}

func (r *metricsFinanceRepo) OpenItems(context.Context, string, string, string, time.Time) ([]types.OpenItemRow, error) {
	return r.items, nil
}

// Unpaid and overdue are the receivables subledger's open sales invoices; a
// credit or an unapplied payment is not unpaid.
func TestDefaultService_GetFinanceMetrics(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	finance := &metricsFinanceRepo{
		stubFinanceRepo: &stubFinanceRepo{},
		snap:            &financerepo.FinanceMetricsSnapshot{InvoicesCount: 3, InvoicedTotal: 1000, ReceivedPayments: 600},
		items: []types.OpenItemRow{
			{Kind: "invoice", Amount: 300, DueDate: today.AddDate(0, 0, -1)},
			{Kind: "invoice", Amount: 100, DueDate: today},
			{Kind: "invoice", Amount: -50},
			{Kind: "payment", Amount: -20},
		},
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(newCompanyMock()), finance: finance}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus()}), finance)

	out, err := svc.GetFinanceMetrics(ctx, types.GetFinanceMetricsRequest{})
	if err != nil {
		t.Fatalf("GetFinanceMetrics: %v", err)
	}
	if out.UnpaidAmount != 400 || out.UnpaidCount != 2 || out.OverdueAmount != 300 || out.OverdueCount != 1 {
		t.Errorf("unpaid %v (%d) overdue %v (%d), want 400 (2) and 300 (1)", out.UnpaidAmount, out.UnpaidCount, out.OverdueAmount, out.OverdueCount)
	}
	if out.TotalInvoiced != 1000 || out.TotalPayments != 600 || out.CollectionRate != 60 {
		t.Errorf("invoiced %v payments %v collection %v, want 1000, 600, 60", out.TotalInvoiced, out.TotalPayments, out.CollectionRate)
	}
}

func TestInvoicesUpdate_WithSeededCRUDSucceeds(t *testing.T) {
	repo := newCompanyMock()
	repo.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "status": "draft",
		"invoice_number": "INV-1", "customer_id": "cust-1", "total": 100.0,
	})

	reg := pluginkit.NewServiceRegistry()

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}), repomock.NoOp{})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	updated, err := svc.Invoices().Update(ctx, "inv-1", map[string]any{"notes": "edited draft"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated == nil {
		t.Fatal("expected updated invoice")
	}
}

type financeRepoForAccountingTests struct {
	repomock.NoOp
	accountsByType map[string]string
	entityRepo     plugincaps.CRUDPort
	// issuedInvoicesJournaled: the fixture's issued invoices were journaled
	// when they were issued, as every issued invoice is.
	issuedInvoicesJournaled bool
}

func (r *financeRepoForAccountingTests) CompanyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error) {
	return testutil.CompanyBaseCurrencyFromRows(ctx, r.entityRepo, tenantID, companyID)
}

func (r *financeRepoForAccountingTests) LatestExchangeRate(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	return testutil.LatestExchangeRateFromRows(ctx, r.entityRepo, tenantID, companyID, from, to, date)
}

func (r *financeRepoForAccountingTests) GetJournalByDedupeKey(_ context.Context, _, _, key string) (*types.Journal, error) {
	if id, ok := strings.CutPrefix(key, "invoice:"); ok && r.issuedInvoicesJournaled {
		return &types.Journal{BaseModel: store.BaseModel{ID: "journal-" + id}, ReferenceType: "invoice", ReferenceID: id, DedupeKey: key, Status: "posted"}, nil
	}
	return nil, nil
}

func (r *financeRepoForAccountingTests) Invoices() store.Repository[types.Invoice] {
	return &stubInvoiceRepo{entityRepo: r.entityRepo}
}

func (r *financeRepoForAccountingTests) Payments() store.Repository[types.Payment] {
	return &stubPaymentRepo{entityRepo: r.entityRepo}
}

func (r *financeRepoForAccountingTests) GetPaymentByID(
	ctx context.Context,
	tid, cid, id string,
) (*types.Payment, error) {
	return r.Payments().GetByID(ctx, tid, cid, id)
}

func (r *financeRepoForAccountingTests) PostingAccount(_ context.Context, _, _, symbol string) (string, error) {
	return r.accountsByType[symbol], nil
}

func (r *financeRepoForAccountingTests) ActivePostingAccounts(_ context.Context, _, _ string, _ []string) (map[string]string, error) {
	return r.accountsByType, nil
}

type stubPaymentRepo struct {
	testutil.NoOpRepository[types.Payment]
	entityRepo plugincaps.CRUDPort
}

func (r *stubPaymentRepo) GetByID(ctx context.Context, _, _, id string) (*types.Payment, error) {
	if r.entityRepo == nil {
		return nil, nil
	}
	raw, err := r.entityRepo.Get(ctx, "Payment", id)
	if err != nil {
		return nil, err
	}
	return conv.ToStructResult[*types.Payment](raw)
}

type stubFinanceTxManager struct{}

func (m *stubFinanceTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func (m *stubFinanceTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func TestProcessInvoiceAccounting_RequiresTenantCompanyScope(t *testing.T) {
	innerRepo := newCompanyMock()
	innerRepo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1"})

	finance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{
			"accounts_receivable": "ar-1",
			"sales_revenue":       "rev-1",
		},
		entityRepo: crud.NewCRUDPort(innerRepo),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(innerRepo), finance: finance}
	tx := &stubFinanceTxManager{}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: tx, Redis: nil}), finance)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{
		InvoiceID: "inv-1",
		TenantID:  "t2",
		CompanyID: "c1",
	})
	if err == nil {
		t.Fatal("expected error when request tenant does not match context scope")
	}
	if !strings.Contains(err.Error(), "mismatch with request scope") {
		t.Fatalf("expected tenant scope mismatch error, got: %v", err)
	}
}

func TestProcessInvoiceAccounting_FailsWhenAccountTypeNotConfigured(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	innerRepo := newCompanyMock()
	innerRepo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "total": 50.0, "status": "sent"})

	finance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{
			"sales_revenue": "rev-1",
		},
		entityRepo: crud.NewCRUDPort(innerRepo),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(innerRepo), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)

	_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{
		InvoiceID: "inv-1",
	})
	if err == nil {
		t.Fatal("expected error when account type is not configured")
	}
	if !strings.Contains(err.Error(), "Accounts receivable") {
		t.Fatalf("expected account resolution error, got: %v", err)
	}
}

type stubFinanceRepo struct {
	repomock.NoOp
	entityRepo     plugincaps.CRUDPort
	accountsByType map[string]string
	createdJournal *types.Journal
	createdEntries []types.TransactionLedger
	journals       []*types.Journal
	journalsByKey  map[string]*types.Journal // by dedupe key
	allocations    []types.InvoiceAllocation
	voided         map[int]bool
}

func (s *stubFinanceRepo) CompanyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error) {
	return testutil.CompanyBaseCurrencyFromRows(ctx, s.entityRepo, tenantID, companyID)
}

func (s *stubFinanceRepo) LatestExchangeRate(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	return testutil.LatestExchangeRateFromRows(ctx, s.entityRepo, tenantID, companyID, from, to, date)
}

func (s *stubFinanceRepo) CreateInvoiceAllocation(_ context.Context, a *types.InvoiceAllocation) error {
	a.ID = fmt.Sprintf("alloc-%d", len(s.allocations)+1)
	s.allocations = append(s.allocations, *a)
	return nil
}

func (s *stubFinanceRepo) VoidInvoiceAllocations(_ context.Context, _, _, sourceType, sourceID string) ([]types.InvoiceAllocation, error) {
	var out []types.InvoiceAllocation
	for i, a := range s.allocations {
		if !s.voided[i] && a.SourceType == sourceType && a.SourceID == sourceID {
			if s.voided == nil {
				s.voided = map[int]bool{}
			}
			s.voided[i] = true
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *stubFinanceRepo) InvoiceAllocationsFrom(_ context.Context, _, _, sourceType, sourceID string) ([]types.InvoiceAllocation, error) {
	var out []types.InvoiceAllocation
	for i, a := range s.allocations {
		if !s.voided[i] && a.SourceType == sourceType && a.SourceID == sourceID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *stubFinanceRepo) GetJournalByDedupeKey(_ context.Context, _, _, key string) (*types.Journal, error) {
	if j, ok := s.journalsByKey[key]; ok {
		return j, nil
	}
	if s.createdJournal != nil && s.createdJournal.DedupeKey == key {
		return s.createdJournal, nil
	}
	return nil, nil
}

func (s *stubFinanceRepo) CreateJournalWithEntries(_ context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	copied := append([]types.TransactionLedger(nil), entries...)
	s.createdJournal = j
	s.createdEntries = copied
	s.journals = append(s.journals, j)
	if j != nil && j.DedupeKey != "" {
		if s.journalsByKey == nil {
			s.journalsByKey = map[string]*types.Journal{}
		}
		s.journalsByKey[j.DedupeKey] = j
	}
	return nil
}

// PostDraftJournal stamps the draft posted (numbered JRN-<id>) and writes its
// ledger lines through the entity repository.
func (s *stubFinanceRepo) PostDraftJournal(ctx context.Context, j *types.Journal, entries []types.TransactionLedger) error {
	j.JournalNumber = "JRN-" + j.ID
	if _, err := s.entityRepo.Update(ctx, "JournalEntry", j.ID, map[string]any{
		"status": "posted", "journal_number": j.JournalNumber, "total_debit": j.TotalDebit, "total_credit": j.TotalCredit,
	}); err != nil {
		return err
	}
	for _, e := range entries {
		if _, err := s.entityRepo.Create(ctx, "TransactionLedger", map[string]any{
			"id": e.ID, "tenant_id": j.TenantID, "company_id": j.CompanyID, "journal_id": j.ID,
			"account_id": e.AccountID, "debit": e.Debit, "credit": e.Credit, "status": "posted",
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *stubFinanceRepo) Invoices() store.Repository[types.Invoice] {
	return &stubInvoiceRepo{entityRepo: s.entityRepo}
}

func (s *stubFinanceRepo) Payments() store.Repository[types.Payment] {
	return nil
}

type stubInvoiceRepo struct {
	testutil.NoOpRepository[types.Invoice]
	entityRepo plugincaps.CRUDPort
}

func (r *stubInvoiceRepo) GetByID(ctx context.Context, _, _, id string) (*types.Invoice, error) {
	if r.entityRepo == nil {
		return nil, nil
	}
	raw, err := r.entityRepo.Get(ctx, "Invoice", id)
	if err != nil {
		return nil, err
	}
	return conv.ToStructResult[*types.Invoice](raw)
}

func (s *stubFinanceRepo) GetPaymentByID(ctx context.Context, _, _, id string) (*types.Payment, error) {
	if s.entityRepo == nil {
		return nil, nil
	}
	raw, err := s.entityRepo.Get(ctx, "Payment", id)
	if err != nil {
		return nil, err
	}
	return conv.ToStructResult[*types.Payment](raw)
}

func (s *stubFinanceRepo) UpdatePaymentStatus(
	ctx context.Context,
	tenantID, companyID, paymentID, status, reason string,
	voided bool,
	voidedByID string,
) error {
	return nil
}

func (s *stubFinanceRepo) PostingAccount(_ context.Context, _, _, symbol string) (string, error) {
	return s.accountsByType[symbol], nil
}

func (s *stubFinanceRepo) ActivePostingAccounts(ctx context.Context, tenantID, companyID string, _ []string) (map[string]string, error) {
	return s.PostingAccounts(ctx, tenantID, companyID)
}

func (s *stubFinanceRepo) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	out := map[string]string{}
	for k, id := range s.accountsByType {
		out[k] = id
	}
	return out, nil
}

func (s *stubFinanceRepo) SetPostingAccount(_ context.Context, _, _, symbol, accountID, _ string) error {
	if s.accountsByType == nil {
		s.accountsByType = map[string]string{}
	}
	s.accountsByType[symbol] = accountID
	return nil
}

type stubEntityRepo struct {
	plugincaps.CRUDPort
	finance financerepo.FinanceRepository
}

func (r *stubEntityRepo) FinanceRepository() financerepo.FinanceRepository {
	return r.finance
}

var (
	_ plugincaps.CRUDPort           = (*stubEntityRepo)(nil)
	_ financerepo.FinanceRepository = (*stubFinanceRepo)(nil)
)

// journaledInvoices marks fixture invoices as journaled when they were issued.
func journaledInvoices(ids ...string) map[string]*types.Journal {
	out := map[string]*types.Journal{}
	for _, id := range ids {
		out["invoice:"+id] = &types.Journal{BaseModel: store.BaseModel{ID: "journal-" + id}, ReferenceType: "invoice", ReferenceID: id, Status: "posted"}
	}
	return out
}
