package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func newHookTestService(t *testing.T, mock *testutil.MockEntityRepository, finance *stubFinanceRepo) (*DefaultService, context.Context) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	if company, _ := mock.Get(ctx, "Company", "c1"); company == nil {
		mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	}
	entityRepo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	finance.entityRepo = entityRepo.CRUDPort
	reg := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance).(*DefaultService)
	overridePort(svc.deps.Registry, plugincaps.CapInvoiceStock, &recordingInvoiceStock{})
	return svc, ctx
}

// newCompanyMock is a mock repository holding company c1 (tenant t1, USD):
// postings read the company base currency.
func newCompanyMock() *testutil.MockEntityRepository {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	return mock
}

func seedHookAccounts(mock *testutil.MockEntityRepository) {
	mock.Seed("Account", map[string]any{"id": "a1", "tenant_id": "t1", "company_id": "c1", "account_code": "1000", "account_type": "asset", "is_active": true})
	mock.Seed("Account", map[string]any{"id": "a2", "tenant_id": "t1", "company_id": "c1", "account_code": "4000", "account_type": "revenue", "is_active": true})
}

type failingGetCRUD struct {
	plugincaps.CRUDPort
	err error
}

func (f failingGetCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	return nil, f.err
}

type failingLockCRUD struct {
	plugincaps.CRUDPort
	err error
}

func (f failingLockCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return nil, 0, f.err
}

func TestFinanceGuardsFailClosedOnReadError(t *testing.T) {
	mock := newCompanyMock()
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	failing := failingGetCRUD{CRUDPort: svc.Repo(), err: errors.New("db down")}
	svc.CompositeService = crud.NewCompositeServiceFromDeps(
		crud.EntityConfig{EntityName: "JournalEntry", Module: "finance"},
		depstest.Complete(pluginkit.ServiceDeps{CRUD: failing}),
	)
	wantRead := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "db down") {
			t.Fatalf("%s = %v, want read error", name, err)
		}
	}
	wantRead("journalBeforeUpdate", svc.journalBeforeUpdate(ctx, "j1", map[string]any{"status": "draft"}))
	wantRead("journalBeforeDelete", svc.journalBeforeDelete(ctx, "j1"))
	wantRead("stampPaymentIdentity", svc.stampPaymentIdentity(ctx, map[string]any{
		"payment_type": "receipt", "reference_type": "invoice", "reference_id": "inv-1",
	}))
	paymentFinance := &stubFinanceRepo{}
	paymentPort := failingLockCRUD{CRUDPort: crud.NewCRUDPort(mock), err: errors.New("db down")}
	paymentFinance.entityRepo = paymentPort
	paymentSvc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: &stubEntityRepo{CRUDPort: paymentPort, finance: paymentFinance}, Registry: pluginkit.NewServiceRegistry(),
		EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{},
	}), paymentFinance).(*DefaultService)
	wantRead("paymentBeforeUpdate", paymentSvc.paymentBeforeUpdate(ctx, "p1", map[string]any{"amount": 10.0, "currency": "USD"}))
	wantRead("paymentBeforeDelete", paymentSvc.paymentBeforeDelete(ctx, "p1"))
	wantRead("guardSaleInvoiceUpdate", svc.guardSaleInvoiceUpdate(ctx, "inv-1", map[string]any{"status": "issued"}))
	wantRead("guardIssuedInvoiceStatus", svc.guardIssuedInvoiceStatus(ctx, "inv-1", map[string]any{"status": "draft"}))
	wantRead("invoiceBeforeDelete", paymentSvc.invoiceBeforeDelete(ctx, "inv-1"))
	missing := failingGetCRUD{CRUDPort: svc.Repo(), err: apperr.NotFound("JournalEntry", "j1")}
	svc.CompositeService = crud.NewCompositeServiceFromDeps(
		crud.EntityConfig{EntityName: "JournalEntry", Module: "finance"},
		depstest.Complete(pluginkit.ServiceDeps{CRUD: missing}),
	)
	if err := svc.journalBeforeDelete(ctx, "j1"); err != nil {
		t.Fatalf("missing journal must pass through: %v", err)
	}
}

func TestVoidAllocations_MissingCreditNoteIsNotFound(t *testing.T) {
	mock := newCompanyMock()
	finance := &stubFinanceRepo{
		allocations: []types.InvoiceAllocation{{
			InvoiceID:  "inv-1",
			SourceType: types.AllocationCreditNote,
			SourceID:   "cn-missing",
			Amount:     25,
		}},
	}
	svc, ctx := newHookTestService(t, mock, finance)
	err := svc.voidAllocations(ctx, "t1", "c1", types.AllocationCreditNote, "cn-missing")
	if !apperr.IsNotFound(err) {
		t.Fatalf("voidAllocations = %v, want NotFound", err)
	}
}

func ledgerLinesFor(t *testing.T, ctx context.Context, mock *testutil.MockEntityRepository, journalID string) []map[string]any {
	t.Helper()
	rows, _, err := crud.NewCRUDPort(mock).List(ctx, "TransactionLedger", map[string]any{"journal_id": journalID}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestGenericJournal_PostingWritesLedgerLinesAndSealsJournal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	entries := []any{
		map[string]any{"account_id": "a1", "debit": 75.0, "credit": 0.0},
		map[string]any{"account_id": "a2", "debit": 0.0, "credit": 75.0},
	}

	draft, err := svc.Journals().Create(ctx, map[string]any{
		"journal_number": "MJ-1", "status": "draft", "journal_date": "2026-03-10", "entries": entries,
		"reference_type": "payment", "reference_id": "pay-1", "is_auto_generated": true, "total_debit": 999.0,
	})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	id := crud.Stringify(draft["id"])
	stored, _ := mock.Get(ctx, "JournalEntry", id)
	if stored["reference_type"] != nil || stored["journal_number"] != nil || stored["is_auto_generated"] != nil || stored["total_debit"] != 75.0 {
		t.Fatalf("client set server fields on a draft: %+v", stored)
	}
	if n := len(ledgerLinesFor(t, ctx, mock, id)); n != 0 {
		t.Fatalf("draft journal wrote %d ledger lines", n)
	}
	if _, err := svc.Journals().Create(ctx, map[string]any{"status": "posted", "entries": entries}); err == nil {
		t.Fatal("creating a posted journal through the generic API must be rejected")
	}
	if _, err := svc.Journals().Update(ctx, id, map[string]any{"status": "posted"}); err == nil {
		t.Fatal("posting through a generic update must be rejected")
	}

	res, err := svc.PostJournal(ctx, types.PostJournalRequest{JournalID: id})
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if n := len(ledgerLinesFor(t, ctx, mock, id)); n != 2 {
		t.Fatalf("posted journal has %d ledger lines, want 2", n)
	}
	if posted, _ := mock.Get(ctx, "JournalEntry", id); posted["status"] != "posted" || posted["journal_number"] != "JRN-"+id || res.Message != "JRN-"+id {
		t.Fatalf("posted journal = %+v (%+v)", posted, res)
	}
	if again, err := svc.PostJournal(ctx, types.PostJournalRequest{JournalID: id}); err != nil || again.JournalID != id {
		t.Fatalf("posting again = %+v, %v", again, err)
	}
	if n := len(ledgerLinesFor(t, ctx, mock, id)); n != 2 {
		t.Fatalf("posting twice wrote %d ledger lines, want 2", n)
	}

	edited := []any{
		map[string]any{"account_id": "a1", "debit": 90.0, "credit": 0.0},
		map[string]any{"account_id": "a2", "debit": 0.0, "credit": 90.0},
	}
	if _, err := svc.Journals().Update(ctx, id, map[string]any{"entries": edited}); err == nil {
		t.Fatal("editing a posted journal must be rejected")
	}
	if err := svc.Journals().Delete(ctx, id); err == nil {
		t.Fatal("deleting a posted journal must be rejected")
	}
}

func TestGenericJournal_PostingRejectsBadContent(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	mock.Seed("FiscalPeriod", map[string]any{"id": "fp", "tenant_id": "t1", "company_id": "c1",
		"start_date": "2026-01-01", "end_date": "2026-01-31", "status": "closed"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	cases := map[string]map[string]any{
		"unbalanced": {"status": "posted", "journal_date": "2026-03-01", "entries": []any{
			map[string]any{"account_id": "a1", "debit": 10.0}, map[string]any{"account_id": "a2", "credit": 9.0}}},
		"unknown account": {"status": "posted", "journal_date": "2026-03-01", "entries": []any{
			map[string]any{"account_id": "ghost", "debit": 10.0}, map[string]any{"account_id": "a2", "credit": 10.0}}},
		"closed period": {"status": "posted", "journal_date": "2026-01-15", "entries": []any{
			map[string]any{"account_id": "a1", "debit": 10.0}, map[string]any{"account_id": "a2", "credit": 10.0}}},
		"created voided": {"status": "voided"},
	}
	for name, data := range cases {
		if _, err := svc.Journals().Create(ctx, data); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
}

// A draft journal needs a date: an empty POST must not create an undated,
// untitled draft.
func TestGenericJournal_CreateRequiresJournalDate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	for name, data := range map[string]map[string]any{
		"empty":        {},
		"blank date":   {"journal_date": "  "},
		"invalid date": {"journal_date": "not-a-date"},
	} {
		if _, err := svc.Journals().Create(ctx, data); !apperr.IsBadRequest(err) {
			t.Fatalf("%s: err = %v, want a validation error", name, err)
		}
	}
	draft, err := svc.Journals().Create(ctx, map[string]any{"journal_date": "2026-03-10"})
	if err != nil || draft["journal_type"] != "general" || draft["status"] != "draft" {
		t.Fatalf("dated draft = %+v, %v", draft, err)
	}
}

func TestPaymentStatusLeavesCompletedOnlyByVoidOncePosted(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{"id": "pay-h", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "direction": "in", "amount": 10.0, "reference_id": "x", "status": "completed"})
	mock.Seed("Payment", map[string]any{"id": "pay-u", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "direction": "in", "amount": 10.0, "reference_id": "x", "status": "completed"})
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"payment:pay-h": {BaseModel: store.BaseModel{ID: "j1"}}}}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.Payments().Update(ctx, "pay-h", map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("status change of a posted payment must be rejected")
	}
	if err := svc.Payments().Delete(ctx, "pay-h"); err == nil {
		t.Fatal("deleting a posted payment must be rejected")
	}
	if _, err := svc.Payments().Update(ctx, "pay-u", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("unposted payment should stay editable: %v", err)
	}
}

// The generic API records finance's own payments only: sale tenders, void
// reversals, return refunds and gift-card loads belong to their modules and
// cannot be created, edited, deleted or voided through it.
func TestGenericPaymentsAreFinanceOwnOnly(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{"id": "pay-sale", "tenant_id": "t1", "company_id": "c1", "amount": 10.0,
		"reference_id": "s1", "reference_type": "sale", "payment_type": "sale_payment", "status": "pending"})
	mock.Seed("Payment", map[string]any{"id": "pay-own", "tenant_id": "t1", "company_id": "c1", "amount": 10.0,
		"reference_id": "inv", "reference_type": "invoice", "payment_type": "receipt", "status": "pending"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	refused := map[string]map[string]any{
		"sale tender":     {"payment_type": "sale_payment", "reference_type": "sale"},
		"void reversal":   {"payment_type": "void_reversal"},
		"return refund":   {"payment_type": "return_refund"},
		"gift-card load":  {"payment_type": "gift_card_load"},
		"sale reference":  {"payment_type": "receipt", "reference_type": "sale"},
		"return referral": {"reference_type": "return"},
	}
	for name, fields := range refused {
		data := map[string]any{"amount": 10.0, "reference_id": "x", "status": "pending"}
		for k, v := range fields {
			data[k] = v
		}
		if _, err := svc.Payments().Create(ctx, data); err == nil {
			t.Errorf("%s: created %+v", name, data)
		}
	}
	if _, err := svc.Payments().Update(ctx, "pay-sale", map[string]any{"amount": 99.0}); err == nil {
		t.Error("edited a sale tender")
	}
	if err := svc.Payments().Delete(ctx, "pay-sale"); err == nil {
		t.Error("deleted a sale tender")
	}
	if _, err := svc.Payments().Update(ctx, "pay-own", map[string]any{"payment_type": "sale_payment"}); err == nil {
		t.Error("turned a receipt into a sale tender")
	}
	if _, err := svc.Payments().Update(ctx, "pay-own", map[string]any{"notes": "bank ref 42"}); err != nil {
		t.Errorf("editing a pending receipt: %v", err)
	}
	if _, err := svc.Payments().Void(ctx, "pay-own"); err == nil {
		t.Error("a payment was voided generically; only voidPaymentAccounting voids it")
	}
}

// A label on the payment of a sale is no reason to post it: the sale has done
// that.
func TestLabelsOnAPaymentOfASale(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{"id": "pay-sale", "tenant_id": "t1", "company_id": "c1", "amount": 10.0, "customer_id": "cu",
		"reference_id": "s1", "reference_type": "sale", "payment_type": "sale_payment", "payment_method": "cash", "status": "completed"})
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.Payments().Update(ctx, "pay-sale", map[string]any{"tags": []any{"gift"}}); err != nil {
		t.Fatalf("a label on the payment of a sale: %v", err)
	}
	if row, err := svc.Payments().Get(ctx, "pay-sale"); err != nil || row["tags"] == nil {
		t.Fatalf("the payment is %+v: %v", row, err)
	}
	if finance.createdJournal != nil {
		t.Fatalf("the money of the sale was posted again: %+v", finance.createdJournal)
	}
	if _, err := svc.Payments().Update(ctx, "pay-sale", map[string]any{"tags": []any{"gift"}, "amount": 99.0}); err == nil {
		t.Fatal("a label let another amount through")
	}
}

func TestInvoiceVoidReversesItsJournal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	issued := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	mock.Seed("Invoice", map[string]any{"id": "inv-v", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-V",
		"customer_id": "cu", "total": 110.0, "amount_paid": 0.0, "status": "sent", "invoice_date": issued,
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 100}}})
	mock.Seed("TransactionLedger", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-inv", "account_id": "ar", "debit": 110.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-inv", "account_id": "rev", "debit": 0.0, "credit": 100.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l3", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-inv", "account_id": "tax", "debit": 0.0, "credit": 10.0})
	origDate := issued
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"invoice:inv-v": {BaseModel: store.BaseModel{ID: "j-inv"}, JournalDate: &origDate}}}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.Invoices().Update(ctx, "inv-v", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void invoice: %v", err)
	}
	if finance.createdJournal == nil || finance.createdJournal.DedupeKey != "invoice_void:inv-v" || finance.createdJournal.ReferenceID != "inv-v" {
		t.Fatalf("no reversal journal: %+v", finance.createdJournal)
	}
	// Dated on the void day, as statements and aging take the invoice off then.
	if d, today := finance.createdJournal.JournalDate, localAccountingDay(time.Now(), time.UTC); d == nil || !d.Equal(today) {
		t.Fatalf("reversal dated %v, want the void day %v", d, today)
	}
	if restocked := recordedStock(t, svc).restocked; len(restocked) != 1 || restocked[0] != "inv-v" {
		t.Fatalf("restocked = %v, want the voided invoice's goods back", restocked)
	}
	var debit, credit float64
	for _, e := range finance.createdEntries {
		debit += e.Debit
		credit += e.Credit
		if e.AccountID == "ar" && e.Credit != 110 {
			t.Fatalf("AR not reversed: %+v", e)
		}
	}
	if debit != 110 || credit != 110 {
		t.Fatalf("reversal unbalanced: debit=%v credit=%v", debit, credit)
	}

	mock.Seed("Invoice", map[string]any{"id": "inv-paid", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-P",
		"customer_id": "cu", "total": 50.0, "amount_paid": 20.0, "status": "partially_paid"})
	if _, err := svc.Invoices().Update(ctx, "inv-paid", map[string]any{"status": "voided"}); err == nil {
		t.Fatal("voiding an invoice with payments applied must be rejected")
	}
}

func TestInvoiceVoidReopensTheSalesOrder(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	issued := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	mock.Seed("SalesOrder", map[string]any{
		"id": "so-1", "tenant_id": "t1", "company_id": "c1", "order_number": "SO-1", "status": "invoiced",
		"converted_to_invoice": true, "converted_invoice_id": "inv-so",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-so", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-SO",
		"customer_id": "cu", "invoice_type": "sales", "sales_order_id": "so-1",
		"total": 0.0, "amount_paid": 0.0, "balance_due": 0.0, "status": "sent", "invoice_date": issued,
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 0}},
	})
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.Invoices().Update(ctx, "inv-so", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void zero invoice: %v", err)
	}
	order, err := crud.NewCRUDPort(mock).Get(ctx, "SalesOrder", "so-1")
	if err != nil {
		t.Fatal(err)
	}
	if order["status"] != "confirmed" || order["converted_invoice_id"] != nil || order["converted_to_invoice"] != false {
		t.Fatalf("order = %+v, want confirmed and unlinked so it can be invoiced again", order)
	}

	mock.Seed("SalesOrder", map[string]any{
		"id": "so-2", "tenant_id": "t1", "company_id": "c1", "order_number": "SO-2", "status": "invoiced",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-keep", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-KEEP",
		"customer_id": "cu", "invoice_type": "sales", "sales_order_id": "so-2",
		"total": 10.0, "amount_paid": 0.0, "status": "sent", "invoice_date": issued,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-other", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-OTHER",
		"customer_id": "cu", "invoice_type": "sales", "sales_order_id": "so-2",
		"total": 5.0, "amount_paid": 0.0, "status": "sent",
	})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-keep-dr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-keep", "account_id": "ar", "debit": 10.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-keep-cr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-keep", "account_id": "rev", "debit": 0.0, "credit": 10.0})
	finance.journalsByKey = map[string]*types.Journal{"invoice:inv-keep": {BaseModel: store.BaseModel{ID: "j-keep"}, JournalDate: &issued}}
	if _, err := svc.Invoices().Update(ctx, "inv-keep", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void one of two invoices: %v", err)
	}
	kept, err := crud.NewCRUDPort(mock).Get(ctx, "SalesOrder", "so-2")
	if err != nil {
		t.Fatal(err)
	}
	if kept["status"] != "invoiced" {
		t.Fatalf("order with another open invoice status = %v, want invoiced", kept["status"])
	}
}

func TestVoidAppliedCreditNoteRestoresTheInvoice(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	issued := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	mock.Seed("Invoice", map[string]any{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1",
		"customer_id": "cu", "invoice_type": "credit_note", "total": 40.0,
		"amount_paid": 40.0, "balance_due": 0.0, "status": "paid", "invoice_date": issued,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"customer_id": "cu", "invoice_type": "sales", "total": 100.0,
		"amount_paid": 40.0, "balance_due": 60.0, "status": "partially_paid", "invoice_date": issued,
	})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-cn-dr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-cn", "account_id": "rev", "debit": 40.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-cn-cr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-cn", "account_id": "ar", "debit": 0.0, "credit": 40.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-fx-dr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-fx", "account_id": "ar", "debit": 4.0, "credit": 0.0})
	mock.Seed("TransactionLedger", map[string]any{"id": "l-fx-cr", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-fx", "account_id": "fx", "debit": 0.0, "credit": 4.0})
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		"invoice:cn-1":           {BaseModel: store.BaseModel{ID: "j-cn"}, Status: "posted", JournalDate: &issued},
		"invoice:inv-1":          {BaseModel: store.BaseModel{ID: "j-inv"}, Status: "posted", JournalDate: &issued},
		"allocation_fx:alloc-cn": {BaseModel: store.BaseModel{ID: "j-fx"}, JournalDate: &issued},
	}, allocations: []types.InvoiceAllocation{{
		ID: "alloc-cn", InvoiceID: "inv-1", SourceType: types.AllocationCreditNote, SourceID: "cn-1", Amount: 40,
	}}}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.Invoices().Update(ctx, "cn-1", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void applied credit note: %v", err)
	}
	inv, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-1")
	if err != nil {
		t.Fatal(err)
	}
	if inv["amount_paid"] != 0.0 || inv["balance_due"] != 100.0 || inv["status"] != "sent" {
		t.Fatalf("invoice after credit note void = %#v", inv)
	}
	note, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "cn-1")
	if err != nil {
		t.Fatal(err)
	}
	// total = amount_paid + balance_due holds for every status (invoices_amount_settlement_chk).
	if note["status"] != "voided" || conv.ToFloat64(note["amount_paid"]) != 0 || conv.ToFloat64(note["balance_due"]) != 40 {
		t.Fatalf("credit note = %#v", note)
	}
	var reversedNote, reversedFX bool
	for _, j := range finance.journals {
		if j == nil {
			continue
		}
		switch j.DedupeKey {
		case "invoice_void:cn-1":
			reversedNote = j.TotalDebit == 40 && j.TotalCredit == 40
		case "allocation_fx_void:alloc-cn":
			reversedFX = j.TotalDebit == 4 && j.TotalCredit == 4
		}
	}
	if !reversedNote || !reversedFX {
		t.Fatalf("reversals note=%v fx=%v journals=%v", reversedNote, reversedFX, finance.journals)
	}
}

type scopedTaxVoidCapture struct{ recordingTaxVoid }

func (c *scopedTaxVoidCapture) VoidTaxEntriesForEntity(ctx context.Context, entity, id, reason string) error {
	if scope := tenant.FromContext(ctx); scope.TenantID != "t1" || scope.CompanyID != "c1" {
		return errors.New("tax void lacks resolved company scope")
	}
	return c.recordingTaxVoid.VoidTaxEntriesForEntity(ctx, entity, id, reason)
}

type scopedInvoiceStockCapture struct{ recordingInvoiceStock }

func (c *scopedInvoiceStockCapture) IssueInvoiceStock(ctx context.Context, invoice map[string]any) error {
	if scope := tenant.FromContext(ctx); scope.TenantID != "t1" || scope.CompanyID != "c1" {
		return errors.New("stock issue lacks resolved company scope")
	}
	return c.recordingInvoiceStock.IssueInvoiceStock(ctx, invoice)
}

func TestInvoiceAfterSaveAdoptsCompanyScopeForStock(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{
		"id": "inv-free", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "sent",
		"total": 0.0, "items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 0.0}},
	})
	svc, _ := newHookTestService(t, mock, &stubFinanceRepo{})
	stock := &scopedInvoiceStockCapture{}
	svc.invoiceStock = stock
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	if err := svc.invoiceAfterSave(ctx, "inv-free"); err != nil {
		t.Fatal(err)
	}
	if len(stock.issued) != 1 || stock.issued[0] != "inv-free" {
		t.Fatalf("issued stock = %v, want inv-free", stock.issued)
	}
}

func TestInvoiceVoidVoidsTaxWhenReversalHasNoLines(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	issued := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	mock.Seed("Invoice", map[string]any{"id": "inv-t", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-T",
		"customer_id": "cu", "total": 10.0, "amount_paid": 0.0, "status": "sent", "invoice_date": issued,
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}})
	origDate := issued
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"invoice:inv-t": {BaseModel: store.BaseModel{ID: "j-empty"}, JournalDate: &origDate}}}
	svc, _ := newHookTestService(t, mock, finance)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	tax := &scopedTaxVoidCapture{}
	svc.taxCalc = tax
	if _, err := svc.Invoices().Update(ctx, "inv-t", map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void invoice: %v", err)
	}
	if len(tax.voided) != 1 || tax.voided[0] != "invoice:inv-t" {
		t.Fatalf("tax voided = %v, want invoice:inv-t", tax.voided)
	}
}

func TestPurchaseInvoiceRequiresSupplierNotCustomer(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	if _, err := svc.Invoices().Create(ctx, map[string]any{"invoice_number": "B-1", "invoice_type": "purchase", "total": 10.0, "supplier_id": "s1"}); err != nil {
		t.Fatalf("purchase invoice with supplier only: %v", err)
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"invoice_number": "B-2", "invoice_type": "purchase", "total": 10.0, "customer_id": "c"}); err == nil {
		t.Fatal("purchase invoice without supplier must be rejected")
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"invoice_number": "S-1", "total": 10.0}); err == nil {
		t.Fatal("sales invoice without customer must be rejected")
	}
}

func TestAccountWithPostedEntriesKeepsCodeAndType(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	mock.Seed("TransactionLedger", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "journal_id": "j", "account_id": "a1", "debit": 5.0})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	if _, err := svc.Accounts().Update(ctx, "a1", map[string]any{"account_type": "expense"}); err == nil {
		t.Fatal("changing the type of a used account must be rejected")
	}
	if err := svc.Accounts().Delete(ctx, "a1"); err == nil {
		t.Fatal("deleting a used account must be rejected")
	}
	if _, err := svc.Accounts().Update(ctx, "a2", map[string]any{"account_type": "income"}); err != nil {
		t.Fatalf("unused account should stay editable: %v", err)
	}
	if _, err := svc.Accounts().Update(ctx, "a1", map[string]any{"account_name": "Cash on hand"}); err != nil {
		t.Fatalf("renaming a used account should be allowed: %v", err)
	}
}

func TestProcessInvoiceAccounting_CreditNoteReversesRevenue(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1",
		"invoice_type": "credit_note", "customer_id": "cu", "total": 110.0, "tax": 10.0, "status": "sent", "invoice_date": "2026-02-03"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev", "sales_returns": "ret", "sales_tax_payable": "tax"}}
	svc, ctx := newHookTestService(t, mock, finance)
	svc.financeRepo = &accountsByTypeFinanceRepo{stubFinanceRepo: finance}

	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "cn-1"}); err != nil {
		t.Fatalf("ProcessInvoiceAccounting: %v", err)
	}
	got := map[string][2]float64{}
	for _, e := range finance.createdEntries {
		got[e.AccountID] = [2]float64{e.Debit, e.Credit}
	}
	if got["ar"] != [2]float64{0, 110} || got["ret"] != [2]float64{100, 0} || got["tax"] != [2]float64{10, 0} {
		t.Fatalf("credit note lines = %v", got)
	}
	if d := finance.createdJournal.JournalDate; d == nil || d.Format("2006-01-02") != "2026-02-03" {
		t.Fatalf("journal not dated on the invoice date: %v", d)
	}
}

func TestHookRow_PropagatesLookupError(t *testing.T) {
	if _, err := hookRow(nil, errors.New("db down")); err == nil {
		t.Fatal("account lookup error was swallowed")
	}
	row, err := hookRow(nil, apperr.NotFound("Account", "a1"))
	if err != nil || row != nil {
		t.Fatalf("not-found should pass through as missing row, got %+v %v", row, err)
	}
}

func TestProcessInvoiceAccounting_RejectsDraftAndVoided(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "d-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "D-1", "customer_id": "cu", "total": 10.0, "status": "draft"})
	mock.Seed("Invoice", map[string]any{"id": "v-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "V-1", "customer_id": "cu", "total": 10.0, "status": "voided"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)
	svc.financeRepo = &accountsByTypeFinanceRepo{stubFinanceRepo: finance}
	for _, id := range []string{"d-1", "v-1"} {
		if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: id}); err == nil {
			t.Fatalf("%s: expected rejection", id)
		}
	}
	if finance.createdJournal != nil {
		t.Fatal("a journal was posted for a draft/voided invoice")
	}
}

func TestProcessPaymentAccounting_RejectsPendingAndMismatchedInvoice(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{"id": "p-pend", "tenant_id": "t1", "company_id": "c1", "amount": 10.0, "payment_method": "cash", "status": "pending"})
	mock.Seed("Payment", map[string]any{"id": "p-draftinv", "tenant_id": "t1", "company_id": "c1", "amount": 10.0, "payment_method": "cash",
		"status": "completed", "reference_type": "invoice", "reference_id": "inv-d"})
	mock.Seed("Payment", map[string]any{"id": "p-odd", "tenant_id": "t1", "company_id": "c1", "amount": 10.0, "payment_method": "barter", "status": "completed"})
	mock.Seed("Invoice", map[string]any{"id": "inv-d", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-D", "customer_id": "cu", "total": 10.0, "status": "draft"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"cash": "cash", "bank": "bank", "accounts_receivable": "ar"}}
	svc, ctx := newHookTestService(t, mock, finance)
	svc.financeRepo = &accountsByTypeFinanceRepo{stubFinanceRepo: finance}
	for _, id := range []string{"p-pend", "p-draftinv", "p-odd"} {
		if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: id}); err == nil {
			t.Fatalf("%s: expected rejection", id)
		}
	}
}

// accountsByTypeFinanceRepo adds chart-of-accounts type lookup and payment
// reads (from the entity mock) to stubFinanceRepo.
type accountsByTypeFinanceRepo struct {
	*stubFinanceRepo
}

func (r *accountsByTypeFinanceRepo) GetPaymentByID(ctx context.Context, _, _, id string) (*types.Payment, error) {
	row, err := r.entityRepo.Get(ctx, "Payment", id)
	if err != nil || row == nil {
		return nil, err
	}
	var p types.Payment
	if err := conv.ToStruct(row, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func TestNewPaymentWithoutStatusIsCompleted(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona Adel"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"cash": "cash", "accounts_receivable": "ar"}}
	svc, ctx := newHookTestService(t, mock, finance)
	created, err := svc.Payments().Create(ctx, map[string]any{"tenant_id": "t1", "company_id": "c1", "amount": 10.0, "currency": "EGP",
		"payment_type": "receipt", "payment_method": "cash", "customer_id": "cust-1", "paid_at": "2026-09-20T10:00:00Z"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	row, _ := mock.Get(ctx, "Payment", crud.Stringify(created["id"]))
	if row["status"] != "completed" || finance.createdJournal == nil {
		t.Fatalf("status = %v, journal = %v; want a completed, journaled receipt", row["status"], finance.createdJournal)
	}
	if row["customer_name"] != "Mona Adel" {
		t.Fatalf("customer_name = %v, want the customer's name on a receipt without an invoice", row["customer_name"])
	}
}

func TestAccountSubtypeMustBelongToItsType(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	base := func(typ, subtype string) map[string]any {
		return map[string]any{"tenant_id": "t1", "company_id": "c1", "account_code": "6100", "account_name": "Office supplies",
			"account_type": typ, "account_subtype": subtype}
	}
	if _, err := svc.Accounts().Create(ctx, base("expense", "accounts_payable")); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("an expense account with the payables subtype: %v, want a validation error", err)
	}
	if _, err := svc.Accounts().Create(ctx, base("expense", "petty_stuff")); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("an unknown subtype: %v, want a validation error", err)
	}
	if _, err := svc.Accounts().Create(ctx, base("expense", "operating_expense")); err != nil {
		t.Fatalf("a matching subtype: %v", err)
	}
	if _, err := svc.Accounts().Update(ctx, "a2", map[string]any{"account_subtype": "cash"}); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("giving a revenue account the cash subtype: %v, want a validation error", err)
	}
	// An account saved before the check with another pairing is still renamed
	// and deactivated; changing its classification must fix the pairing.
	mock.Seed("Account", map[string]any{"id": "legacy", "tenant_id": "t1", "company_id": "c1", "account_code": "9971",
		"account_name": "Bank", "account_type": "asset", "account_subtype": "bank", "is_active": true})
	if _, err := svc.Accounts().Update(ctx, "legacy", map[string]any{"account_name": "Main bank", "is_active": false}); err != nil {
		t.Fatalf("renaming and deactivating a legacy account: %v", err)
	}
	if _, err := svc.Accounts().Update(ctx, "legacy", map[string]any{"account_type": "liability"}); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("reclassifying a legacy account without fixing its subtype: %v, want a validation error", err)
	}
}

func TestPendingReceiptAmountCanBeEdited(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{"id": "pay-own", "tenant_id": "t1", "company_id": "c1", "amount": 5.0, "currency": "EGP",
		"payment_type": "receipt", "status": "pending"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	if _, err := svc.Payments().Update(ctx, "pay-own", map[string]any{"amount": 7.5}); err != nil {
		t.Fatalf("edit a pending receipt's amount: %v", err)
	}
}

// An invoice a live credit note still credits is not cancelled under it: the
// note's own reversal would be undone twice. Cancelling the note first frees it.
func TestCancelInvoiceRefusedWhileACreditNoteCreditsIt(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	issued := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"customer_id": "cu", "invoice_type": "sales", "total": 100.0,
		"amount_paid": 0.0, "balance_due": 100.0, "status": "sent", "invoice_date": issued,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1",
		"customer_id": "cu", "invoice_type": "credit_note", "credited_invoice_id": "inv-1", "total": 30.0,
		"amount_paid": 0.0, "balance_due": 30.0, "status": "sent", "invoice_date": issued,
	})
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		"invoice:inv-1": {BaseModel: store.BaseModel{ID: "j-inv"}, Status: "posted", JournalDate: &issued},
	}}
	svc, ctx := newHookTestService(t, mock, finance)
	_, err := svc.Invoices().Update(ctx, "inv-1", map[string]any{"status": "cancelled"})
	if err == nil || !strings.Contains(err.Error(), "credit notes issued against this invoice") {
		t.Fatalf("cancel credited invoice err = %v", err)
	}
	if inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-1"); inv["status"] != "sent" {
		t.Fatalf("invoice = %#v, want it still sent", inv)
	}

	if _, err := mock.Update(ctx, "Invoice", "cn-1", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Update(ctx, "inv-1", map[string]any{"status": "cancelled"}); err != nil &&
		strings.Contains(err.Error(), "credit notes issued against this invoice") {
		t.Fatalf("cancel after the note was cancelled: %v", err)
	}
}

type recordingBankUnmatchRepo struct {
	*stubFinanceRepo
	calls []string
}

func (r *recordingBankUnmatchRepo) LockBankStatementLinesOfJournal(ctx context.Context, tenantID, companyID, journalID string) ([]types.BankStatementLine, error) {
	r.calls = append(r.calls, tenantID+":"+companyID+":"+journalID)
	if companyID == "" {
		return nil, apperr.Validation("company_id required")
	}
	return r.stubFinanceRepo.LockBankStatementLinesOfJournal(ctx, tenantID, companyID, journalID)
}

func TestGenericJournal_RecurringServerFieldsAndVoidingResolvingCompanyScope(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedHookAccounts(mock)
	finance := &recordingBankUnmatchRepo{stubFinanceRepo: &stubFinanceRepo{}}
	svc, ctx := newHookTestService(t, mock, finance.stubFinanceRepo)
	finance.entityRepo = svc.Repo()
	// Swap financeRepo on a clean service using the recording wrapper so bank unmatch captures scope.
	entityRepo := &stubEntityRepo{CRUDPort: svc.Repo(), finance: finance}
	reg := pluginkit.NewServiceRegistry()
	svc = newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance).(*DefaultService)
	overridePort(svc.deps.Registry, plugincaps.CapInvoiceStock, &recordingInvoiceStock{})

	entries := []any{
		map[string]any{"account_id": "a1", "debit": 50.0, "credit": 0.0},
		map[string]any{"account_id": "a2", "debit": 0.0, "credit": 50.0},
	}
	draft, err := svc.Journals().Create(ctx, map[string]any{
		"journal_date":        "2026-03-10",
		"entries":             entries,
		"is_recurring":        true,
		"recurring_frequency": "monthly",
		"recurring_next_date": "2026-04-10",
		"recurring_end_date":  "2026-12-31",
	})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	id := crud.Stringify(draft["id"])
	stored, _ := mock.Get(ctx, "JournalEntry", id)
	for _, f := range []string{"is_recurring", "recurring_frequency", "recurring_next_date", "recurring_end_date"} {
		if stored[f] != nil {
			t.Fatalf("client spoofing %s on create must be stripped: %+v", f, stored)
		}
	}
	if _, err := svc.Journals().Update(ctx, id, map[string]any{
		"is_recurring":        true,
		"recurring_frequency": "weekly",
		"recurring_next_date": "2026-03-17",
		"recurring_end_date":  "2026-06-01",
	}); err != nil {
		t.Fatalf("update draft: %v", err)
	}
	stored, _ = mock.Get(ctx, "JournalEntry", id)
	for _, f := range []string{"is_recurring", "recurring_frequency", "recurring_next_date", "recurring_end_date"} {
		if stored[f] != nil {
			t.Fatalf("client spoofing %s on update must not stick: %+v", f, stored)
		}
	}

	if _, err := svc.PostJournal(ctx, types.PostJournalRequest{JournalID: id}); err != nil {
		t.Fatalf("post: %v", err)
	}
	// Mark journal recurring directly (simulating setJournalRecurrence).
	if _, err := mock.Update(ctx, "JournalEntry", id, map[string]any{
		"is_recurring": true, "recurring_frequency": "monthly", "recurring_next_date": "2026-04-10",
	}); err != nil {
		t.Fatal(err)
	}

	// Tenant-wide caller (CompanyID omitted in ctx) voids the manual recurring journal.
	tenantWideCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
	if _, err := svc.Journals().Update(tenantWideCtx, id, map[string]any{"status": "voided"}); err != nil {
		t.Fatalf("void posted recurring journal from tenant-wide scope: %v", err)
	}
	voided, _ := mock.Get(ctx, "JournalEntry", id)
	if voided["is_recurring"] != false {
		t.Fatalf("voided journal is_recurring = %v, want false", voided["is_recurring"])
	}
	if len(finance.calls) != 1 || finance.calls[0] != "t1:c1:"+id {
		t.Fatalf("unmatch calls = %v, want [t1:c1:%s]", finance.calls, id)
	}
	lines := ledgerLinesFor(t, ctx, mock, id)
	if len(lines) != 2 || lines[0]["status"] != "voided" || lines[1]["status"] != "voided" {
		t.Fatalf("ledger lines after void = %+v, want status=voided", lines)
	}
}
