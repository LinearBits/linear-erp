package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// countingJournalLookupRepo counts invoice-journal lookups: the auto-journal
// hook checks once, and ProcessInvoiceAccounting checks again in its posting
// transaction, so 2 means the invoice was journaled.
type countingJournalLookupRepo struct {
	*financeRepoForAccountingTests
	lookups int
}

func (r *countingJournalLookupRepo) GetJournalByDedupeKey(_ context.Context, _, _, _ string) (*types.Journal, error) {
	r.lookups++
	return nil, nil
}

// recordingInvoiceStock records the invoices whose goods ship or return.
type recordingInvoiceStock struct{ issued, restocked []string }

func (r *recordingInvoiceStock) IssueInvoiceStock(_ context.Context, invoice map[string]any) error {
	r.issued = append(r.issued, crud.Stringify(invoice["id"]))
	return nil
}

func (r *recordingInvoiceStock) RestockVoidedInvoice(_ context.Context, invoice map[string]any) error {
	r.restocked = append(r.restocked, crud.Stringify(invoice["id"]))
	return nil
}

func invoiceJournalTestService(t *testing.T, invoice map[string]any) (*DefaultService, *countingJournalLookupRepo, context.Context) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	mock := newCompanyMock()
	invoice["tenant_id"], invoice["company_id"] = "t1", "c1"
	mock.Seed("Invoice", invoice)
	mock.Seed("vendor", map[string]any{"id": "s-1", "tenant_id": "t1", "company_id": "c1", "name": "Supplier"})
	finance := &countingJournalLookupRepo{financeRepoForAccountingTests: &financeRepoForAccountingTests{
		accountsByType: map[string]string{"accounts_receivable": "ar-1", "sales_revenue": "rev-1", "sales_returns": "ret-1", "accounts_payable": "ap-1", "general_expense": "exp-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}}
	repo := &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance).(*DefaultService)
	overridePort(svc.deps.Registry, plugincaps.CapInvoiceStock, &recordingInvoiceStock{})
	return svc, finance, ctx
}

// A POS sale's invoice is covered by the sale journal: journaling it again
// (the Invoices page re-saves it and calls processInvoiceAccounting) would
// book the receivable and revenue twice for an already-paid sale.
func TestProcessInvoiceAccounting_POSSaleInvoiceIsNotJournaled(t *testing.T) {
	svc, finance, ctx := invoiceJournalTestService(t, map[string]any{
		"id": "inv-pos", "total": 115.0, "tax": 15.0, "invoice_number": "INV-00000001", "status": "paid", "sale_id": "sale-1", "customer_id": "c-1",
	})
	out, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-pos"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success || out.JournalID != "" || finance.lookups != 0 {
		t.Fatalf("out=%+v lookups=%d", out, finance.lookups)
	}
}

func TestJournalIssuedInvoice(t *testing.T) {
	cases := []struct {
		name    string
		invoice map[string]any
		lookups int
		ships   bool
	}{
		{"issued sales invoice is journaled and ships on save", map[string]any{"status": "sent", "invoice_type": "sales"}, 3, true},
		{"draft is not journaled", map[string]any{"status": "draft"}, 0, false},
		{"POS sale invoice is covered by the sale journal", map[string]any{"status": "paid", "sale_id": "sale-1"}, 0, false},
		{"issued purchase invoice is journaled on save", map[string]any{"status": "sent", "invoice_type": "purchase", "supplier_id": "s-1", "items": []any{map[string]any{"description": "Cleaning", "quantity": 1, "unit_price": 100}}}, 3, false},
		{"issued credit note does not ship", map[string]any{"status": "sent", "invoice_type": "credit_note"}, 3, false},
		{"zero-total goods invoice ships without a revenue journal", map[string]any{"status": "sent", "invoice_type": "sales", "total": 0.0}, 1, true},
		{"zero-total service invoice has nothing to post", map[string]any{"status": "sent", "invoice_type": "sales", "total": 0.0, "items": []any{map[string]any{"description": "goodwill", "quantity": 1, "unit_price": 0}}}, 0, false},
		{"voided is not journaled", map[string]any{"status": "voided"}, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv := map[string]any{"id": "inv-1", "total": 100.0, "invoice_number": "INV1", "customer_id": "c-1",
				"items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 100}}}
			for k, v := range c.invoice {
				inv[k] = v
			}
			svc, finance, ctx := invoiceJournalTestService(t, inv)
			if err := svc.invoiceAfterSave(ctx, "inv-1"); err != nil {
				t.Fatal(err)
			}
			if finance.lookups != c.lookups {
				t.Fatalf("journal lookups = %d, want %d", finance.lookups, c.lookups)
			}
			if shipped := len(recordedStock(t, svc).issued) == 1; shipped != c.ships {
				t.Fatalf("shipped = %v, want %v", shipped, c.ships)
			}
		})
	}
}

func TestCancelDraftInvoiceDoesNotReverseUnshippedStock(t *testing.T) {
	svc, finance, ctx := invoiceJournalTestService(t, map[string]any{
		"id": "draft", "status": "draft", "invoice_type": "sales",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 100}},
	})
	if err := svc.invoiceBeforeVoid(ctx, "draft", map[string]any{"status": "cancelled"}); err != nil {
		t.Fatal(err)
	}
	if len(recordedStock(t, svc).restocked) != 0 || finance.lookups != 0 {
		t.Fatalf("draft triggered stock or journal reversal: %+v, %d lookups", recordedStock(t, svc), finance.lookups)
	}
}

func TestIssuedInvoiceMarksSalesOrderInvoiced(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("SalesOrder", map[string]any{
		"id": "so-1", "tenant_id": "t1", "company_id": "c1", "status": "confirmed",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"invoice_type": "sales", "status": "sent", "customer_id": "c-1", "total": 100.0, "tax": 0.0,
		"sales_order_id": "so-1",
		"items":          []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0}},
	})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)
	if err := svc.invoiceAfterSave(ctx, "inv-1"); err != nil {
		t.Fatal(err)
	}
	order, err := mock.Get(ctx, "SalesOrder", "so-1")
	if err != nil {
		t.Fatal(err)
	}
	if crud.Stringify(order["status"]) != "invoiced" || order["converted_invoice_id"] != "inv-1" || order["converted_to_invoice"] != true {
		t.Fatalf("order = %+v, want invoiced and linked to inv-1", order)
	}
}

func TestIssuedInvoiceRefusesAPendingSalesOrder(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("SalesOrder", map[string]any{
		"id": "so-1", "tenant_id": "t1", "company_id": "c1", "status": "pending",
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"invoice_type": "sales", "status": "sent", "customer_id": "c-1", "total": 100.0,
		"sales_order_id": "so-1",
		"items":          []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0}},
	})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)
	err := svc.invoiceAfterSave(ctx, "inv-1")
	if err == nil || !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want a conflict", err)
	}
}

// An issued invoice always has its journal: a posting the ledger refuses
// fails the save instead of leaving an issued, unjournaled invoice.
func TestJournalIssuedInvoice_RefusedPostingFailsTheSave(t *testing.T) {
	svc, _, ctx := invoiceJournalTestService(t, map[string]any{
		"id": "inv-1", "total": 100.0, "invoice_number": "INV1", "customer_id": "c-1", "status": "sent", "currency": "USD",
	})
	repo := svc.Repo()
	if _, err := repo.Update(ctx, "Company", "c1", map[string]any{"currency": "EGP"}); err != nil {
		t.Fatal(err)
	}
	err := svc.invoiceAfterSave(ctx, "inv-1")
	if err == nil || !strings.Contains(err.Error(), "exchange rate") {
		t.Fatalf("err = %v, want the missing exchange rate refusal", err)
	}
}

// recordedStock is the invoice stock fake registered on svc's registry.
func recordedStock(t *testing.T, svc *DefaultService) *recordingInvoiceStock {
	t.Helper()
	port, err := pluginkit.ResolveCapability(context.Background(), svc.deps.Registry, pluginkit.InvoiceStockCapability)
	if err != nil {
		t.Fatalf("resolve invoice stock: %v", err)
	}
	return port.(*recordingInvoiceStock)
}

func (r *recordingInvoiceStock) RestockCreditNote(context.Context, map[string]any) error { return nil }

func (r *recordingInvoiceStock) UnstockVoidedCreditNote(context.Context, map[string]any) error {
	return nil
}
