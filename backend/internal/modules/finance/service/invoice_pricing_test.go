package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func newInvoicePricingService(t *testing.T) (*DefaultService, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-1", "tenant_id": "tenant-1", "currency": "USD"})
	for _, id := range []string{"p1", "p2"} {
		repo.Seed("Product", map[string]any{"id": id, "tenant_id": "tenant-1", "company_id": "company-1"})
	}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}), repomock.NoOp{}).(*DefaultService)
	registry.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crud.NewCRUDPort(repo)))
	// VAT 14% on every line.
	overridePort(registry, plugincaps.CapTaxCalculation, flatVAT{rate: 14})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "actor-1"})
	return svc, ctx
}

func TestInvoicePricingPreservesCreditNoteSourceLine(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	doc := map[string]any{
		"invoice_type": invoicekind.TypeCreditNote, "credited_invoice_id": "original",
		"items": []map[string]any{{"product_id": "p1", "quantity": 1, "unit_price": 10, "credited_invoice_line": 0}},
	}
	if err := svc.priceInvoice(ctx, doc); err != nil {
		t.Fatal(err)
	}
	items := doc["items"].([]map[string]any)
	if line, ok := conv.AsFloat64(items[0]["credited_invoice_line"]); !ok || line != 0 {
		t.Fatalf("priced item lost the original line: %+v", items[0])
	}
}

// A booking's fee line keeps its product for the tax and says that nothing is
// handed over; no other line may say so, and a credit note's never does.
func TestInvoicePricingKeepsNoStockOnABookingFeeOnly(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	fee := func(kind string, line map[string]any) map[string]any {
		line["product_id"], line["quantity"], line["unit_price"], line["no_stock"] = "p1", 1, 10, true
		return map[string]any{"invoice_type": kind, "items": []map[string]any{line}}
	}
	doc := fee(invoicekind.TypeSales, map[string]any{"appointment_id": "ap-1"})
	if err := svc.priceInvoice(ctx, doc); err != nil {
		t.Fatal(err)
	}
	if line := doc["items"].([]map[string]any)[0]; line["no_stock"] != true || line["product_id"] != "p1" || line["tax_amount"] != 1.4 {
		t.Fatalf("fee line = %+v", line)
	}
	if err := svc.priceInvoice(ctx, fee(invoicekind.TypeSales, map[string]any{})); !apperr.IsBadRequest(err) {
		t.Fatalf("goods sold without leaving stock: %v", err)
	}
	note := fee(invoicekind.TypeCreditNote, map[string]any{})
	if err := svc.priceInvoice(ctx, note); err != nil {
		t.Fatal(err)
	}
	if line := note["items"].([]map[string]any)[0]; line["no_stock"] != nil {
		t.Fatalf("credit note line = %+v", line)
	}
}

// A new invoice is priced from its lines; client totals and payments are
// ignored, and a draft has no number.
func TestInvoiceCreateIsPricedByTheServer(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 50, "subtotal": 1},
			map[string]any{"product_id": "p2", "quantity": 1, "unit_price": 100, "discount": 10, "discount_type": "percent"},
		},
		"discount":       10,
		"subtotal":       1,
		"tax":            1,
		"total":          1,
		"amount_paid":    500,
		"invoice_number": "MINE-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Lines 100 and 90, less the header discount 10: 180, VAT 25.20.
	if created["subtotal"] != 180.0 || created["tax"] != 25.2 || created["total"] != 205.2 {
		t.Fatalf("subtotal/tax/total = %v/%v/%v, want 180/25.2/205.2", created["subtotal"], created["tax"], created["total"])
	}
	if created["amount_paid"] != 0.0 || created["balance_due"] != 205.2 || created["payment_status"] != "unpaid" {
		t.Fatalf("paid/balance/payment status = %v/%v/%v", created["amount_paid"], created["balance_due"], created["payment_status"])
	}
	if created["status"] != "draft" || created["invoice_type"] != "sales" || created["invoice_number"] != nil {
		t.Fatalf("status/type/number = %v/%v/%v", created["status"], created["invoice_type"], created["invoice_number"])
	}
	items := created["items"].([]map[string]any)
	if items[0]["subtotal"] != 100.0 || items[1]["subtotal"] != 90.0 || items[1]["discount_type"] != "percent" {
		t.Fatalf("lines = %+v", items)
	}
	if taxes := items[0]["taxes"].([]any); len(taxes) != 1 {
		t.Fatalf("line taxes = %+v", items[0]["taxes"])
	}
}

// A draft is repriced when its lines change; an issued invoice is not.
func TestInvoiceUpdateRepricesDrafts(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1",
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 100}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	updated, err := svc.Invoices().Update(ctx, id, map[string]any{
		"items": []any{map[string]any{"product_id": "p1", "quantity": 3, "unit_price": 100}},
		"total": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated["total"] != 342.0 || updated["balance_due"] != 342.0 {
		t.Fatalf("total/balance = %v/%v, want 342", updated["total"], updated["balance_due"])
	}

	if _, err := svc.Repo().Update(ctx, "Invoice", id, map[string]any{"status": "sent", "invoice_number": "INV-00000001"}); err != nil {
		t.Fatal(err)
	}
	patch := map[string]any{"items": []any{map[string]any{"product_id": "p1", "quantity": 9, "unit_price": 100}}}
	if err := svc.invoiceNormalizeUpdate(ctx, id, patch); !apperr.IsConflict(err) {
		t.Fatalf("issued invoice edit: %v, want forbidden", err)
	}
}

func TestInvoiceRefusals(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	cases := map[string]map[string]any{
		"unknown type":        {"customer_id": "c", "invoice_type": "bill"},
		"issued, no lines":    {"customer_id": "c", "status": "sent"},
		"issued, zero":        {"customer_id": "c", "status": "sent", "items": []any{map[string]any{"description": "goodwill", "quantity": 1, "unit_price": 0}}},
		"line without item":   {"customer_id": "c", "items": []any{map[string]any{"quantity": 1, "unit_price": 5}}},
		"discount too big":    {"customer_id": "c", "discount": 6, "items": []any{map[string]any{"product_id": "p", "quantity": 1, "unit_price": 5}}},
		"invalid discount":    {"customer_id": "c", "discount": "not-a-number", "items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 5}}},
		"missing sales order": {"customer_id": "c", "sales_order_id": "so-missing", "items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 5}}},
	}
	for name, data := range cases {
		if _, err := svc.Invoices().Create(ctx, data); err == nil {
			t.Errorf("%s: created", name)
		}
	}
}

type lockingInvoiceCRUD struct {
	plugincaps.CRUDPort
	locked *bool
}

func (p lockingInvoiceCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "SalesOrder" {
		*p.locked = true
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func (p lockingInvoiceCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Invoice" && !*p.locked {
		return nil, 0, errors.New("invoice checked before sales order lock")
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestOrderInvoiceLocksSalesOrderBeforeChecking(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SalesOrder", map[string]any{"id": "so-locked", "tenant_id": "tenant-1", "company_id": "company-1"})
	repo.Seed("Invoice", map[string]any{
		"id": "inv-open", "tenant_id": "tenant-1", "company_id": "company-1",
		"sales_order_id": "so-locked", "status": "draft", "invoice_type": invoicekind.TypeSales,
	})
	locked := false
	port := lockingInvoiceCRUD{CRUDPort: crud.NewCRUDPort(repo), locked: &locked}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: pluginkit.NewServiceRegistry()}), repomock.NoOp{}).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "actor-1"})
	if err := svc.rejectOpenSalesOrderInvoice(ctx, map[string]any{
		"sales_order_id": "so-locked", "company_id": "company-1", "invoice_type": invoicekind.TypeSales,
	}); err != nil || !locked {
		t.Fatalf("order invoice checked without locking its order: %v", err)
	}
}

func TestIssueInvoiceAllowsZeroTotalGoods(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	goods := map[string]any{
		"id": "inv-free", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_number": "INV-FREE",
		"invoice_type": invoicekind.TypeSales, "status": "sent", "total": 0.0,
		"items": []map[string]any{{"product_id": "p1", "quantity": 1.0, "unit_price": 0.0}},
	}
	if err := svc.issueInvoice(ctx, goods, invoicekind.Sales); err != nil {
		t.Fatal(err)
	}
	service := map[string]any{
		"invoice_type": invoicekind.TypeSales, "status": "sent", "total": 0.0, "invoice_number": "INV-SVC",
		"items": []map[string]any{{"description": "goodwill", "quantity": 1.0, "unit_price": 0.0}},
	}
	if err := svc.issueInvoice(ctx, service, invoicekind.Sales); err == nil {
		t.Fatal("a zero service invoice must be refused")
	}
}

func TestIssueInvoiceDefaultsToCompanyCalendarDay(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Update(ctx, "Company", "company-1", map[string]any{"timezone": "Africa/Cairo"}); err != nil {
		t.Fatal(err)
	}
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)}
	invoice := map[string]any{
		"invoice_type": "sales", "status": "sent", "invoice_number": "INV-1", "total": 10.0, "payment_terms": "net_30",
		"items": []map[string]any{{"description": "Service", "quantity": 1.0, "unit_price": 10.0}},
	}
	if err := svc.issueInvoice(ctx, invoice, invoicekind.Sales); err != nil {
		t.Fatal(err)
	}
	if invoice["invoice_date"].(time.Time).Format(time.DateOnly) != "2026-12-01" || invoice["due_at"].(time.Time).Format(time.DateOnly) != "2026-12-31" {
		t.Fatalf("invoice date %v, due date %v", invoice["invoice_date"], invoice["due_at"])
	}
	if !invoice["issued_at"].(time.Time).Equal(svc.deps.Now(ctx)) {
		t.Fatalf("issue timestamp = %v, want the actual issue instant", invoice["issued_at"])
	}
}

func TestLinkedInvoiceMustUseTheSalesOrderCustomer(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "SalesOrder", map[string]any{
		"id": "so-customer", "tenant_id": "tenant-1", "company_id": "company-1", "customer_id": "customer-1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-2", "sales_order_id": "so-customer", "status": "draft",
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("linking an invoice to a different customer's order: %v", err)
	}
}

func TestSetInvoiceDates_DueFromPaymentTerms(t *testing.T) {
	issued := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	doc := map[string]any{"invoice_date": issued, "payment_terms": "net_30", "terms": "Pay within 90 days"}
	if err := setInvoiceDates(doc, issued); err != nil {
		t.Fatal(err)
	}
	if due, _ := doc["due_at"].(time.Time); !due.Equal(issued.AddDate(0, 0, 30)) {
		t.Fatalf("due_at = %v, want 30 days after the invoice date", doc["due_at"])
	}
	given := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	doc = map[string]any{"invoice_date": issued, "payment_terms": "net_30", "due_at": given}
	if err := setInvoiceDates(doc, issued); err != nil {
		t.Fatal(err)
	}
	if doc["due_at"] != given {
		t.Fatalf("a given due_at must be kept, got %v", doc["due_at"])
	}
}

func TestSetInvoiceDatesRejectsMalformedExplicitDates(t *testing.T) {
	for _, field := range []string{"invoice_date", "due_at"} {
		doc := map[string]any{field: "2026-10-01extra"}
		if err := setInvoiceDates(doc, time.Now()); err == nil {
			t.Fatalf("invalid %s was replaced with a default", field)
		}
	}
	if err := setInvoiceDates(map[string]any{"due_at": (*time.Time)(nil)}, time.Now()); err != nil {
		t.Fatalf("missing due date pointer should use the default: %v", err)
	}
}

func TestSetInvoiceDates_PaymentTermsUseNetPeriod(t *testing.T) {
	issued := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		term string
		days int
	}{
		{"2/10 Net 30", 30},
		{"net_30", 30},
		{"30", 30},
		{"30 days", 30},
		{"Net 30 days", 30},
		{"due on receipt", 0},
	} {
		doc := map[string]any{"invoice_date": issued, "payment_terms": tc.term}
		if err := setInvoiceDates(doc, issued); err != nil {
			t.Fatalf("%q: %v", tc.term, err)
		}
		if got := doc["due_at"].(time.Time); !got.Equal(issued.AddDate(0, 0, tc.days)) {
			t.Fatalf("%q due_at = %v, want %d days", tc.term, got, tc.days)
		}
	}
	for _, term := range []string{"Net 30 Net 60", "Net 30 or 60", "Net 0"} {
		if err := setInvoiceDates(map[string]any{"invoice_date": issued, "payment_terms": term}, issued); err == nil {
			t.Fatalf("ambiguous payment terms %q were accepted", term)
		}
	}
}

// flatVAT taxes every line at rate percent under a single "vat" rule.
type flatVAT struct {
	plugincaps.TaxCalculationPort
	rate float64
}

func (flatVAT) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (v flatVAT) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, l := range lines {
		tax := l.Net * v.rate / 100
		if l.PriceIncludesTax {
			tax = l.Net * v.rate / (100 + v.rate)
		}
		out[i] = plugincaps.LineTax{Tax: tax, Rate: v.rate, Rules: []plugincaps.LineTaxRule{{RuleID: "vat", Rate: v.rate, Tax: tax}}}
	}
	return out, nil
}

// When the company's prices include tax, a sales invoice backs the VAT out
// of its lines and a supplier bill still adds it on top.
func TestInvoicePricesIncludeTax(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Update(ctx, "Company", "company-1", map[string]any{"prices_include_tax": true}); err != nil {
		t.Fatal(err)
	}
	items := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 114}}
	sale, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if sale["subtotal"] != 100.0 || sale["tax"] != 14.0 || sale["total"] != 114.0 {
		t.Fatalf("sales invoice subtotal/tax/total = %v/%v/%v, want 100/14/114", sale["subtotal"], sale["tax"], sale["total"])
	}
	bill, err := svc.Invoices().Create(ctx, map[string]any{"supplier_id": "supplier-1", "invoice_type": "purchase", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if bill["subtotal"] != 114.0 || bill["tax"] != 15.96 || bill["total"] != 129.96 {
		t.Fatalf("bill subtotal/tax/total = %v/%v/%v, want 114/15.96/129.96", bill["subtotal"], bill["tax"], bill["total"])
	}
}

func TestInvoiceCreate_GoodsReceiptLinkDoesNotBypassPricing(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"supplier_id":      "supplier-1",
		"invoice_type":     "purchase",
		"status":           "draft",
		"goods_receipt_id": "gr-1",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10, "subtotal": 10},
		},
		"subtotal": 10.0,
		"tax":      0.0,
		"total":    10.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created["tax"] != 1.4 || created["total"] != 11.4 || created["subtotal"] != 10.0 || created["balance_due"] != 11.4 {
		t.Fatalf("goods-receipt draft = tax %v total %v subtotal %v balance %v, want 1.4/11.4/10/11.4",
			created["tax"], created["total"], created["subtotal"], created["balance_due"])
	}
}

func TestInvoiceSaleLinkIsReservedForCheckout(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	data := map[string]any{
		"customer_id": "customer-1",
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
	}
	data["sale_id"] = "sale-1"
	if _, err := svc.Invoices().Create(ctx, data); !apperr.IsConflict(err) {
		t.Fatalf("client-created sale invoice: %v, want forbidden", err)
	}
	delete(data, "sale_id")
	created, err := svc.Invoices().Create(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Update(ctx, created["id"].(string), map[string]any{"sale_id": "sale-1"}); !apperr.IsConflict(err) {
		t.Fatalf("client-linked sale invoice: %v, want forbidden", err)
	}
}

func TestInvoiceUpdateProtectsCalculatedAndIssuedFields(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1",
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	for _, patch := range []map[string]any{
		{"total": 1.0}, {"amount_paid": 10.0}, {"payment_status": "paid"}, {"invoice_number": "MINE-1"},
	} {
		if _, err := svc.Invoices().Update(ctx, id, patch); !apperr.IsConflict(err) {
			t.Fatalf("draft patch %v: %v, want forbidden", patch, err)
		}
	}
	if _, err := svc.Repo().Update(ctx, "Invoice", id, map[string]any{"status": "sent", "invoice_number": "INV-1"}); err != nil {
		t.Fatal(err)
	}
	for _, patch := range []map[string]any{
		{"items": []any{map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 10}}},
		{"total": 1.0}, {"customer_id": "customer-2"}, {"goods_receipt_id": "gr-1"}, {"exchange_rate": 2.0},
	} {
		if _, err := svc.Invoices().Update(ctx, id, patch); !apperr.IsConflict(err) {
			t.Fatalf("issued patch %v: %v, want forbidden", patch, err)
		}
	}
	if err := svc.invoiceNormalizeUpdate(ctx, id, map[string]any{"notes": "corrected", "total": created["total"]}); err != nil {
		t.Fatalf("unchanged total in issued form: %v", err)
	}
}

func TestInvoicePaymentStatusRequiresAllocation(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	data := map[string]any{
		"customer_id": "customer-1",
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
		"status":      "paid",
	}
	if _, err := svc.Invoices().Create(ctx, data); !apperr.IsConflict(err) {
		t.Fatalf("new paid invoice: %v, want forbidden", err)
	}
	delete(data, "status")
	created, err := svc.Invoices().Create(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	if _, err := svc.Invoices().Update(ctx, id, map[string]any{"status": "paid"}); !apperr.IsConflict(err) {
		t.Fatalf("draft marked paid: %v, want forbidden", err)
	}
	if _, err := svc.Repo().Update(ctx, "Invoice", id, map[string]any{"status": "sent", "invoice_number": "INV-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Update(ctx, id, map[string]any{"status": "partially_paid"}); !apperr.IsConflict(err) {
		t.Fatalf("issued invoice marked partially paid: %v, want forbidden", err)
	}
	if _, err := svc.Repo().Update(ctx, "Invoice", id, map[string]any{"status": "paid", "amount_paid": created["total"], "balance_due": 0.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Update(ctx, id, map[string]any{"status": "sent"}); !apperr.IsConflict(err) {
		t.Fatalf("paid invoice marked sent: %v, want forbidden", err)
	}
}

// numberingDB answers document number allocations with a counter.
type numberingDB struct {
	db.Pool
	next int64
}

func (n *numberingDB) QueryRow(context.Context, string, ...any) pgx.Row {
	n.next++
	return numberRow(n.next)
}

type numberRow int64

func (r numberRow) Scan(dest ...any) error {
	*dest[0].(*int64) = int64(r)
	return nil
}

// Cancelling a draft does not issue it: it needs no lines or total and is
// not dated. It is numbered, as every invoice that is not a draft is.
func TestCancellingDraftInvoiceDoesNotIssueIt(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	svc.deps.DB = &numberingDB{}
	empty, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := svc.Invoices().Update(ctx, empty["id"].(string), map[string]any{"status": "cancelled"}); err != nil || out["invoice_number"] == nil {
		t.Fatalf("cancelling a draft without lines: %+v, %v", out, err)
	}
	if out, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "status": "cancelled"}); err != nil || out["invoice_number"] == nil {
		t.Fatalf("saving a new invoice cancelled: %+v, %v", out, err)
	}
	draft, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1",
		"items":       []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := svc.Invoices().Update(ctx, draft["id"].(string), map[string]any{"status": "cancelled"})
	if err != nil {
		t.Fatal(err)
	}
	if cancelled["status"] != "cancelled" || cancelled["invoice_number"] == nil || cancelled["invoice_date"] != nil {
		t.Fatalf("cancelled draft: status/number/date = %v/%v/%v, want cancelled, numbered and undated",
			cancelled["status"], cancelled["invoice_number"], cancelled["invoice_date"])
	}
}

// A quick receipt's draft bill is priced at the costs stock went in at,
// which are before tax: it says so, and the tax is added on top even where
// supplier prices otherwise include it.
func TestBillStatingItsPricesExcludeTax(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "SystemSetting", map[string]any{"tenant_id": "tenant-1", "company_id": "company-1",
		"category": "tax", "setting_key": "purchase_prices_include_tax", "setting_value": `true`}); err != nil {
		t.Fatal(err)
	}
	items := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 100}}
	inclusive, err := svc.Invoices().Create(ctx, map[string]any{"supplier_id": "supplier-1", "invoice_type": "purchase", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if inclusive["total"] != 100.0 {
		t.Fatalf("bill under the inclusive setting total = %v, want 100", inclusive["total"])
	}
	stated, err := svc.Invoices().Create(ctx, map[string]any{"supplier_id": "supplier-1", "invoice_type": "purchase", "items": items,
		"raw_payload": map[string]any{"prices_include_tax": false}})
	if err != nil {
		t.Fatal(err)
	}
	if stated["subtotal"] != 100.0 || stated["tax"] != 14.0 || stated["total"] != 114.0 {
		t.Fatalf("bill at costs before tax = %v/%v/%v, want 100/14/114", stated["subtotal"], stated["tax"], stated["total"])
	}
}

// An order's invoice skips the credit and price checks the order passed, and
// issuing it closes the order: it is issued only while it bills the order as
// confirmed.
// An order's invoices bill what it still has open: each line part of an
// order line at its price and prorated discount, within what the other
// issued invoices left, with its share of the order discount (the rest of it
// on the invoice that closes the order).
func TestOrderInvoicesBillOnlyWhatIsOpen(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "SalesOrder", map[string]any{
		"id": "so-bill", "tenant_id": "tenant-1", "company_id": "company-1", "customer_id": "c",
		"status": "confirmed", "discount_amount": 10,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 4, "unit_price": 50, "discount": 20},
			map[string]any{"description": "Setup", "quantity": 1, "unit_price": 20, "discount": 10, "discount_type": "percent"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	invoice := func(discount float64, items ...map[string]any) map[string]any {
		return map[string]any{"sales_order_id": "so-bill", "discount": discount, "items": items}
	}
	// Order net: 4×50−20 = 180 and 20−10% = 18, so 198.
	first := invoice(2.27, map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 50, "discount": 5})
	if err := svc.checkOrderInvoiceBillsOrder(ctx, first, invoicekind.Sales); err != nil {
		t.Fatalf("a quarter of the first line: %v", err)
	}
	if got := first["items"].([]map[string]any)[0][orderbilling.LineField]; got != 0 {
		t.Fatalf("line stamped with order line %v, want 0", got)
	}
	for name, doc := range map[string]map[string]any{
		"more than ordered":      invoice(0, map[string]any{"product_id": "p1", "quantity": 5, "unit_price": 50, "discount": 25}),
		"price raised":           invoice(0, map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 60, "discount": 5}),
		"discount deepened":      invoice(0, map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 50, "discount": 30}),
		"line not on the order":  invoice(0, map[string]any{"product_id": "p2", "quantity": 1, "unit_price": 9}),
		"order discount too big": invoice(9, map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 50, "discount": 5}),
	} {
		if err := svc.checkOrderInvoiceBillsOrder(ctx, doc, invoicekind.Sales); !apperr.IsBadRequest(err) {
			t.Errorf("%s: err = %v, want the invoice refused", name, err)
		}
	}
	// An invoice for 2 issued: 2 are left, and the closing invoice carries
	// the rest of the order discount.
	if _, err := svc.Repo().Create(ctx, "Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "tenant-1", "company_id": "company-1", "sales_order_id": "so-bill",
		"invoice_type": "sales", "status": "sent", "discount": 4.55,
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 50, "discount": 10, orderbilling.LineField: 0}},
	}); err != nil {
		t.Fatal(err)
	}
	over := invoice(0, map[string]any{"product_id": "p1", "quantity": 3, "unit_price": 50, "discount": 15})
	if err := svc.checkOrderInvoiceBillsOrder(ctx, over, invoicekind.Sales); !apperr.IsBadRequest(err) ||
		!strings.Contains(err.Error(), "only 2 of that sales order line is left") {
		t.Fatalf("billing 3 of the 2 left: %v", err)
	}
	closing := invoice(5.45,
		map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 50, "discount": 10},
		map[string]any{"description": "Setup", "quantity": 1, "unit_price": 20, "discount": 10, "discount_type": "percent"},
	)
	if err := svc.checkOrderInvoiceBillsOrder(ctx, closing, invoicekind.Sales); err != nil {
		t.Fatalf("the invoice that closes the order: %v", err)
	}
}

// A sales invoice raised on its own below a product's minimum price needs a
// supervisor, as a sales order below it needs their approval.
func TestDirectInvoiceBelowMinimumPriceNeedsASupervisor(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "Product", map[string]any{
		"id": "p-floor", "tenant_id": "tenant-1", "company_id": "company-1", "name": "Bolt", "min_price": 90,
	}); err != nil {
		t.Fatal(err)
	}
	invoice := func(price, discount float64) map[string]any {
		return map[string]any{
			"tenant_id": "tenant-1", "company_id": "company-1", "customer_id": "c", "discount": discount,
			"items": []map[string]any{{"product_id": "p-floor", "quantity": 2, "unit_price": price}},
		}
	}
	as := func(role string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "actor-1", Role: role})
	}
	for name, doc := range map[string]map[string]any{
		"price below":            invoice(80, 0),
		"invoice discount below": invoice(100, 30),
	} {
		err := svc.checkSalesInvoiceMinPrice(as("cashier"), doc, invoicekind.Sales)
		if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Bolt below the minimum price") {
			t.Errorf("%s: err = %v, want it to need a supervisor", name, err)
		}
		if err := svc.checkSalesInvoiceMinPrice(as("supervisor"), doc, invoicekind.Sales); err != nil {
			t.Errorf("%s issued by a supervisor: %v", name, err)
		}
	}
	if err := svc.checkSalesInvoiceMinPrice(as("cashier"), invoice(95, 0), invoicekind.Sales); err != nil {
		t.Fatalf("at or above the minimum: %v", err)
	}
	ordered := invoice(80, 0)
	ordered["sales_order_id"] = "so-1"
	if err := svc.checkSalesInvoiceMinPrice(as("cashier"), ordered, invoicekind.Sales); err != nil {
		t.Fatalf("an order's invoice was checked at the order: %v", err)
	}
}

func TestDirectInvoiceMinimumPrice_ForeignCurrencyUsesDocumentDecimals(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-1", "tenant_id": "tenant-1", "currency": "USD"})
	repo.Seed("Product", map[string]any{
		"id": "p-kwd", "tenant_id": "tenant-1", "company_id": "company-1", "name": "Gold Pin", "min_price": 100.40,
	})
	repo.Seed("Currency", map[string]any{
		"id": "cur-kwd", "tenant_id": "tenant-1", "code": "KWD", "decimal_places": 3, "is_active": true,
	})
	repo.Seed("ExchangeRate", map[string]any{
		"id": "fx-kwd", "tenant_id": "tenant-1", "company_id": "company-1",
		"from_currency": "KWD", "to_currency": "USD", "rate": 100.0, "effective_date": "2026-01-01",
	})
	crudPort := crud.NewCRUDPort(repo)
	finRepo := &stubFinanceRepo{entityRepo: crudPort}
	entityRepo := &stubEntityRepo{CRUDPort: crudPort, finance: finRepo}
	registry := pluginkit.NewServiceRegistry()
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: entityRepo, Registry: registry}), finRepo).(*DefaultService)
	registry.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(entityRepo))
	overridePort(registry, plugincaps.CapTaxCalculation, flatVAT{rate: 14})
	cashier := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "actor-1", Role: "cashier"})
	doc := map[string]any{
		"tenant_id": "tenant-1", "company_id": "company-1", "customer_id": "c",
		"currency": "KWD", "invoice_date": "2026-02-01",
		"items": []map[string]any{{"product_id": "p-kwd", "quantity": 1, "unit_price": 1.004}},
	}
	if err := svc.checkSalesInvoiceMinPrice(cashier, doc, invoicekind.Sales); err != nil {
		t.Fatalf("1.004 KWD (= 100.40 USD) must meet the 100.40 USD floor: %v", err)
	}
}
