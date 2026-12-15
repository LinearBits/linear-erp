package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopedTaxEntryCapture struct {
	noTaxRules
	called bool
}

func (c *scopedTaxEntryCapture) PersistTaxEntriesForOrder(ctx context.Context, _, _ string, _ []map[string]any) error {
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "t1" || scope.CompanyID != "c1" {
		return errors.New("tax entry call lacks resolved company scope")
	}
	c.called = true
	return nil
}

func TestProcessInvoiceAccounting_PurchaseInvoice(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed(
		"Invoice",
		map[string]any{
			"id":             "pinv-1",
			"tenant_id":      "t1",
			"company_id":     "c1",
			"total":          250.0,
			"invoice_number": "PINV-000001",
			"invoice_type":   "purchase",
			"supplier_id":    "sup-1",
		},
	)

	finance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{
			"accounts_payable": "ap-1",
			"general_expense":  "exp-1",
		},
		entityRepo: crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)

	out, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "pinv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success || out.JournalID == "" {
		t.Fatalf("%+v", out)
	}
}

func TestProcessInvoiceAccounting_Success(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed(
		"Invoice",
		map[string]any{"id": "inv-77", "tenant_id": "t1", "company_id": "c1", "total": 100.0, "invoice_number": "INV1"},
	)

	finance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{
			"accounts_receivable": "ar-1",
			"sales_revenue":       "rev-1",
		},
		entityRepo: crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)

	out, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-77"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success {
		t.Fatalf("%+v", out)
	}
	if out.JournalID == "" {
		t.Fatal("expected journal_id")
	}
}

func TestProcessInvoiceAccounting_AdoptedCompanyScopesTaxEntries(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{
		"id": "inv-tax", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "sent",
		"invoice_number": "INV-TAX", "total": 110.0, "tax": 10.0,
		"items": []map[string]any{{"taxes": []map[string]any{{"rule_id": "r1", "rate": 10.0, "amount": 10.0}}}},
	})
	finance := &financeRepoForAccountingTests{accountsByType: map[string]string{
		"accounts_receivable": "ar-1", "sales_revenue": "rev-1", "sales_tax_payable": "tax-1",
	}, entityRepo: crud.NewCRUDPort(mock)}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	reg := pluginkit.NewServiceRegistry()
	tax := &scopedTaxEntryCapture{}
	reg.Register(plugincaps.CapTaxCalculation, tax)
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: repo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{},
	}), finance)
	out, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-tax", CompanyID: "c1"})
	if err != nil || out == nil || !out.Success || !tax.called {
		t.Fatalf("adopted-company posting = %+v, err = %v, tax called = %v", out, err, tax.called)
	}
}

func TestProcessInvoiceAccounting_RequiresInvoiceID(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	mock := newCompanyMock()
	finance := &financeRepoForAccountingTests{entityRepo: crud.NewCRUDPort(mock)}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)
	_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestProcessPaymentAccounting_Success(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed(
		"Payment",
		map[string]any{"status": "completed", "id": "pay-1", "tenant_id": "t1", "company_id": "c1", "amount": 100.0, "payment_method": "cash"},
	)

	finance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{
			"cash":                "cash-1",
			"accounts_receivable": "ar-1",
		},
		entityRepo: crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)

	out, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success {
		t.Fatalf("%+v", out)
	}
	if out.JournalID == "" {
		t.Fatal("expected journal_id")
	}
}

func TestProcessPaymentAccounting_UpdatesInvoiceThroughTypedService(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{"status": "completed",
		"id": "pay-invoice-1", "tenant_id": "t1", "company_id": "c1",
		"amount": 40.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-payment-1",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-payment-1", "tenant_id": "t1", "company_id": "c1",
		"invoice_number": "INV-PAYMENT-1", "customer_id": "customer-1", "total": 100.0,
		"amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})

	finance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{
			"cash":                "cash-1",
			"accounts_receivable": "ar-1",
		},
		entityRepo: crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance,
	)

	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-invoice-1"}); err != nil {
		t.Fatal(err)
	}
	updated, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-payment-1")
	if err != nil {
		t.Fatal(err)
	}
	if updated["payment_status"] != "partially_paid" || updated["amount_paid"] != 40.0 || updated["balance_due"] != 60.0 {
		t.Fatalf("invoice balance update = %#v", updated)
	}
	// Repair 107: status must also move off "sent", or a lifecycle/list filter
	// that reads status (not payment_status) never sees the partial payment.
	if updated["status"] != "partially_paid" {
		t.Fatalf("invoice status update = %#v, want partially_paid", updated["status"])
	}
}

func TestProcessPaymentAccounting_SequentialPaymentsUseLatestInvoiceBalance(t *testing.T) {
	redisServer, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(redisServer.Close)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	for _, payment := range []map[string]any{
		{"id": "pay-seq-1", "status": "completed", "tenant_id": "t1", "company_id": "c1", "amount": 40.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-seq-1"},
		{"id": "pay-seq-2", "status": "completed", "tenant_id": "t1", "company_id": "c1", "amount": 50.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-seq-1"},
		{"id": "pay-seq-over", "status": "completed", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-seq-1"},
	} {
		mock.Seed("Payment", payment)
	}
	mock.Seed("Invoice", map[string]any{
		"id": "inv-seq-1", "tenant_id": "t1", "company_id": "c1",
		"invoice_number": "INV-SEQ-1", "customer_id": "customer-1", "total": 100.0,
		"amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})

	finance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: redisClient,
	}), finance)

	for _, paymentID := range []string{"pay-seq-1", "pay-seq-2"} {
		if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: paymentID}); err != nil {
			t.Fatalf("process %s: %v", paymentID, err)
		}
	}
	updated, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-seq-1")
	if err != nil {
		t.Fatal(err)
	}
	if updated["amount_paid"] != 90.0 || updated["balance_due"] != 10.0 {
		t.Fatalf("sequential invoice balance = %#v", updated)
	}

	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-seq-over"}); err == nil {
		t.Fatal("expected overpayment to be rejected")
	}
	afterRejected, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-seq-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterRejected["amount_paid"] != 90.0 || afterRejected["balance_due"] != 10.0 {
		t.Fatalf("rejected overpayment changed invoice = %#v", afterRejected)
	}
}

func TestProcessPaymentAccounting_IgnoresStaleInvoiceCache(t *testing.T) {
	redisServer, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(redisServer.Close)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{"status": "completed",
		"id": "pay-stale-1", "tenant_id": "t1", "company_id": "c1",
		"amount": 50.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-stale-1",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-stale-1", "tenant_id": "t1", "company_id": "c1",
		"invoice_number": "INV-STALE-1", "customer_id": "customer-1", "total": 100.0,
		"amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})

	finance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: redisClient,
	}), finance)

	if _, err := svc.Invoices().Get(ctx, "inv-stale-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := crud.NewCRUDPort(mock).Update(ctx, "Invoice", "inv-stale-1", map[string]any{
		"amount_paid": 40.0, "balance_due": 60.0,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-stale-1"}); err != nil {
		t.Fatal(err)
	}
	updated, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-stale-1")
	if err != nil {
		t.Fatal(err)
	}
	if updated["amount_paid"] != 90.0 || updated["balance_due"] != 10.0 {
		t.Fatalf("payment used stale cached balance: %#v", updated)
	}
	visible, err := svc.Invoices().Get(ctx, "inv-stale-1")
	if err != nil {
		t.Fatal(err)
	}
	if visible["amount_paid"] != 90.0 || visible["balance_due"] != 10.0 {
		t.Fatalf("post-commit cache was not cleared: %#v", visible)
	}
}

type trackingFinanceRepo struct {
	*financeRepoForAccountingTests
	journal     *types.Journal
	createCalls int
}

func (r *trackingFinanceRepo) GetJournalByDedupeKey(_ context.Context, _, _, key string) (*types.Journal, error) {
	if r.journal != nil && r.journal.DedupeKey == key {
		return r.journal, nil
	}
	return r.financeRepoForAccountingTests.GetJournalByDedupeKey(context.Background(), "", "", key)
}

func (r *trackingFinanceRepo) CreateJournalWithEntries(
	_ context.Context,
	journal *types.Journal,
	_ []types.TransactionLedger,
) error {
	r.createCalls++
	copyJournal := *journal
	r.journal = &copyJournal
	return nil
}

func TestProcessPaymentAccounting_SamePaymentIsIdempotent(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	mock := newCompanyMock()
	mock.Seed("Payment", map[string]any{"status": "completed",
		"id": "pay-idempotent-1", "tenant_id": "t1", "company_id": "c1",
		"amount": 40.0, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-idempotent-1",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-idempotent-1", "tenant_id": "t1", "company_id": "c1",
		"invoice_number": "INV-IDEMPOTENT-1", "customer_id": "customer-1", "total": 100.0,
		"amount_paid": 0.0, "balance_due": 100.0, "status": "sent",
	})

	baseFinance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true,
		accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: baseFinance}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{},
	}), finance)

	first, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-idempotent-1"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-idempotent-1"})
	if err != nil {
		t.Fatal(err)
	}
	if first.JournalID != second.JournalID || finance.createCalls != 1 {
		t.Fatalf("idempotency result first=%+v second=%+v creates=%d", first, second, finance.createCalls)
	}
	updated, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-idempotent-1")
	if err != nil {
		t.Fatal(err)
	}
	if updated["amount_paid"] != 40.0 || updated["balance_due"] != 60.0 {
		t.Fatalf("retry reapplied payment: %#v", updated)
	}
}

func TestProcessPaymentAccounting_RequiresPaymentID(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	mock := newCompanyMock()
	finance := &financeRepoForAccountingTests{entityRepo: crud.NewCRUDPort(mock)}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), finance,
	)
	_, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

type paymentGetErrRepo struct {
	stubEntityRepo
}

func (p *paymentGetErrRepo) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "Payment" {
		return nil, errors.New("not found")
	}
	return p.stubEntityRepo.Get(ctx, entity, id)
}

func TestProcessPaymentAccounting_GetPaymentFails(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	mock := newCompanyMock()
	baseFinance := &financeRepoForAccountingTests{
		accountsByType: map[string]string{"cash": "c1", "accounts_receivable": "ar"},
		entityRepo:     crud.NewCRUDPort(mock),
	}
	baseRepo := stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: baseFinance}
	repo := &paymentGetErrRepo{stubEntityRepo: baseRepo}
	svc := newTestService(
		depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}, Redis: nil}), baseFinance,
	)
	_, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "missing-pay"})
	if err == nil {
		t.Fatal("expected error")
	}
}
