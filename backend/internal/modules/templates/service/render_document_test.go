package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func newRenderFixture(t *testing.T) (*testutil.MockEntityRepository, types.Service) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seed := func(entity string, row map[string]any) {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		repo.Seed(entity, row)
	}
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "name": "Noor Shop", "tax_id": "123-456", "currency": "EGP"})
	seed("Customer", map[string]any{"id": "cust-1", "full_name": "Amal Hassan", "email": "amal@example.com"})
	seed("Product", map[string]any{"id": "p-1", "name": "Basmati rice"})
	seed("Invoice", map[string]any{
		"id": "inv-1", "invoice_number": "INV-2026-0001", "invoice_date": "2026-09-01", "customer_id": "cust-1",
		"currency": "EGP", "subtotal": 100.0, "tax": 14.0, "total": 114.0, "balance_due": 114.0, "status": "sent",
		"items": []any{map[string]any{"product_id": "p-1", "quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0, "tax_amount": 14.0}},
	})
	repo.Seed("Invoice", map[string]any{"id": "inv-other", "tenant_id": "t1", "company_id": "c2", "invoice_number": "X", "total": 1.0})
	reg := pluginkit.NewServiceRegistry()
	port := crud.NewCRUDPort(repo)
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return repo, NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg}), noPartials{repository.NewRepository(nil, port)}, templateengine.NewPartialRegistry())
}

// noPartials is the templates repository without the SQL-kept partials.
type noPartials struct{ types.Repository }

func (noPartials) ListPartials(context.Context, string, string) ([]templateengine.TemplatePartial, error) {
	return nil, nil
}

// A document prints from what is stored: the invoice, its customer, its
// lines (product names looked up) and the company.
func TestRenderDocument_StandardLayoutFromStoredInvoice(t *testing.T) {
	_, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.TemplateID != "" {
		t.Fatalf("template = %q, want the standard layout", got.TemplateID)
	}
	for _, want := range []string{"Invoice INV-2026-0001", "Noor Shop", "Amal Hassan", "Basmati rice", "114.00 EGP", "123-456"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("document lacks %q:\n%s", want, got.HTML)
		}
	}
}

// One template of a kind is the default. The one that was is told about too, so
// that nobody who follows the templates is left with two.
func TestTheFormerDefaultTemplateIsAnnounced(t *testing.T) {
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	_, svc := newRenderFixture(t)
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	var ids []string
	for _, name := range []string{"Old", "New"} {
		made, err := svc.Create(admin, map[string]any{"name": name, "category": "invoice", "content": "<p>x</p>", "is_default": true, "is_active": true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, crud.Stringify(made["id"]))
	}
	told := recorder.Events()
	if len(told) != 1 || told[0].Type != events.EntityUpdated || told[0].EntityID != ids[0] || told[0].Payload["entity_type"] != "Template" || told[0].Payload["is_default"] != false {
		t.Fatalf("told %+v, want that %s is no longer the default", told, ids[0])
	}
}

// Each invoice type prints under its own title.
func TestRenderDocument_TitleFollowsInvoiceType(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	for invoiceType, title := range map[string]string{
		"sales": "Invoice", "credit_note": "Credit note", "purchase": "Bill", "purchase_credit_note": "Supplier credit note",
	} {
		id := "inv-" + invoiceType
		repo.Seed("Invoice", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_type": invoiceType,
			"invoice_number": "N-1", "customer_id": "cust-1", "total": 10.0, "status": "sent"})
		got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: id})
		if err != nil {
			t.Fatalf("%s: %v", invoiceType, err)
		}
		if !strings.Contains(got.HTML, title+" N-1") {
			t.Fatalf("%s prints without the title %q:\n%s", invoiceType, title, got.HTML)
		}
	}
}

func TestRenderDocument_CompanyDefaultTemplateAndAccess(t *testing.T) {
	repo, svc := newRenderFixture(t)
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	if _, err := svc.Create(admin, map[string]any{"name": "Raw", "category": "invoice", "content": "{{{document.number}}}"}); err == nil {
		t.Fatal("a template with unescaped output was saved")
	}
	if _, err := svc.Create(admin, map[string]any{"name": "Letters", "category": "letter", "content": "x"}); err == nil {
		t.Fatal("a template of a category nothing prints was saved")
	}
	first, err := svc.Create(admin, map[string]any{"name": "Old", "category": "invoice", "content": "<p>old</p>", "is_default": true, "is_active": true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(admin, map[string]any{"name": "Short", "category": "invoice", "content": "<p>{{document.number}} {{formatCurrency document.total document.currency}}</p>", "is_default": true, "is_active": true})
	if err != nil {
		t.Fatal(err)
	}
	if old, _ := repo.Get(admin, "Template", crud.Stringify(first["id"])); old["is_default"] != false {
		t.Fatalf("the earlier default is still default: %v", old)
	}
	got, err := svc.RenderDocument(admin, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.TemplateID != crud.Stringify(second["id"]) || !strings.Contains(got.HTML, "INV-2026-0001 114.00 EGP") {
		t.Fatalf("rendered = %+v", got)
	}

	// Another company's document is not found; a caller who cannot view
	// invoices cannot print one.
	if _, err := svc.RenderDocument(admin, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-other"}); !apperr.IsNotFound(err) {
		t.Fatalf("other company's invoice: err = %v", err)
	}
	outsider := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u2", Role: "kitchen_staff"})
	if _, err := svc.RenderDocument(outsider, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"}); !apperr.IsForbidden(err) {
		t.Fatalf("caller without invoice:view: err = %v", err)
	}
}

func TestPreviewContent_SampleDocument(t *testing.T) {
	_, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.PreviewContent(ctx, "purchase_order", svc.StandardTemplate())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, "Purchase order DOC-0001") || !strings.Contains(got.HTML, "Sample Customer") {
		t.Fatalf("preview = %s", got.HTML)
	}
	if _, err := svc.PreviewContent(ctx, "invoice", "{{{x}}}"); err == nil {
		t.Fatal("previewed unescaped output")
	}
}

// A line prints its own discount, not quantity x price less its amount: with
// tax-inclusive prices the amount also excludes the tax, which is not a
// discount.
func TestRenderDocument_LineDiscountIsTheLinesOwnDiscount(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	repo.Seed("Invoice", map[string]any{
		"id": "inv-incl", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-9", "customer_id": "cust-1",
		"currency": "EGP", "subtotal": 280.0, "tax": 39.2, "total": 319.2, "status": "sent",
		"items": []any{
			// Tax-inclusive, no discount: 114 asked, 14 of it tax.
			map[string]any{"product_id": "p-1", "quantity": 1.0, "unit_price": 114.0, "subtotal": 100.0, "tax_amount": 14.0},
			// 10% off 2 x 50.
			map[string]any{"product_id": "p-1", "quantity": 2.0, "unit_price": 50.0, "discount": 10.0, "discount_type": "percent", "subtotal": 90.0, "tax_amount": 12.6},
			// 5 off 100.
			map[string]any{"product_id": "p-1", "quantity": 1.0, "unit_price": 100.0, "discount": 5.0, "subtotal": 95.0, "tax_amount": 13.3},
		},
	})
	tpl, err := svc.Create(ctx, map[string]any{
		"name": "Lines", "category": "invoice", "is_active": true,
		"content": "{{#each lines}}[{{discount}}/{{tax}}/{{amount}}]{{/each}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-incl", TemplateID: crud.Stringify(tpl["id"])})
	if err != nil {
		t.Fatal(err)
	}
	if want := "[0/14/100][10/12.6/90][5/13.3/95]"; got.HTML != want {
		t.Fatalf("lines = %s, want %s", got.HTML, want)
	}
}

// The stored subtotal of a server-priced document is after the header
// discount; the printout shows it before, so subtotal − discount + tax is the
// total, as on screen.
func TestRenderDocument_SubtotalBeforeHeaderDiscount(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	repo.Seed("Invoice", map[string]any{
		"id": "inv-disc", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-10", "customer_id": "cust-1",
		"currency": "EGP", "subtotal": 1120.98, "discount": 7.77, "tax": 156.94, "total": 1277.92, "status": "sent",
		"items": []any{map[string]any{"product_id": "p-1", "quantity": 1.0, "unit_price": 1128.75, "subtotal": 1128.75}},
	})
	tpl, err := svc.Create(ctx, map[string]any{
		"name": "Totals", "category": "invoice", "is_active": true,
		"content": "{{document.subtotal}}-{{document.discount}}+{{document.tax}}={{document.total}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-disc", TemplateID: crud.Stringify(tpl["id"])})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1128.75-7.77+156.94=1277.92"; got.HTML != want {
		t.Fatalf("totals = %s, want %s", got.HTML, want)
	}
}

// Terms print as words; a credit note prints no due date or terms; a business
// customer's tax ID is printed.
func TestRenderDocument_TermsAndCreditNote(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	repo.Seed("Customer", map[string]any{"id": "cust-b", "tenant_id": "t1", "company_id": "c1", "full_name": "Cairo Grocers", "tax_id": "987-654"})
	for id, invoiceType := range map[string]string{"inv-net": "sales", "cn-net": "credit_note"} {
		repo.Seed("Invoice", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_type": invoiceType,
			"invoice_number": "N-" + id, "customer_id": "cust-b", "total": 10.0, "status": "sent",
			"payment_terms": "net_30", "due_at": "2026-11-09"})
	}
	inv, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-net"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inv.HTML, "Terms: Net 30") || !strings.Contains(inv.HTML, "Tax ID: 987-654") {
		t.Fatalf("invoice lacks its terms or the customer's tax ID:\n%s", inv.HTML)
	}
	cn, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "cn-net"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cn.HTML, "Terms:") || strings.Contains(cn.HTML, "Due:") {
		t.Fatalf("credit note prints terms or a due date:\n%s", cn.HTML)
	}
}

// A sales invoice prints the company's invoice footer (Settings > Sales & CRM);
// a credit note does not.
func TestRenderDocument_InvoiceFooter(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "Bank: NBE") {
		t.Fatal("a footer printed before one was saved")
	}
	repo.Seed("SystemSetting", map[string]any{"id": "s-f", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "invoice_footer", "setting_value": `"Bank: NBE 0012345"`})
	repo.Seed("Invoice", map[string]any{"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "invoice_number": "CN-1", "total": 5.0, "status": "sent"})
	got, err = svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, "Bank: NBE 0012345") {
		t.Fatalf("invoice lacks the footer:\n%s", got.HTML)
	}
	cn, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "cn-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cn.HTML, "Bank: NBE") {
		t.Fatal("a credit note printed the invoice footer")
	}
}

// A supplier's bill names the supplier as the supplier, not as the one billed.
func TestRenderDocument_BillNamesTheSupplier(t *testing.T) {
	repo, svc := newRenderFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "tenant_id": "t1", "company_id": "c1", "name": "Delta Home Supplies"})
	repo.Seed("Invoice", map[string]any{"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": "purchase",
		"invoice_number": "BILL-1", "supplier_id": "v-1", "total": 10.0, "status": "sent"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "bill-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "Bill to") || !strings.Contains(got.HTML, "Supplier") || !strings.Contains(got.HTML, "Delta Home Supplies") {
		t.Fatalf("bill should name Delta Home Supplies as the supplier:\n%s", got.HTML)
	}
	sales, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sales.HTML, "Bill to") {
		t.Fatalf("a sales invoice still bills its customer:\n%s", sales.HTML)
	}
}

// A purchase order prints subtotal − discount + tax = total: its stored
// subtotal is after the order discount, so the printout adds it back.
func TestRenderDocument_PurchaseOrderDiscountAddsUp(t *testing.T) {
	repo, svc := newRenderFixture(t)
	repo.Seed("Vendor", map[string]any{"id": "v-1", "tenant_id": "t1", "company_id": "c1", "name": "Delta Foods"})
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "order_number": "PO-000001", "supplier_id": "v-1",
		"currency": "EGP", "subtotal": 90.0, "discount_total": 10.0, "tax_total": 12.6, "total": 102.6, "status": "approved",
	})
	repo.Seed("PurchaseOrderItem", map[string]any{
		"id": "poi-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "product_id": "p-1",
		"quantity": 2.0, "unit_price": 50.0, "line_total": 100.0,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "purchase_order", EntityID: "po-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"PO-000001", "Delta Foods", "100.00 EGP", "10.00 EGP", "102.60 EGP"} {
		if !strings.Contains(got.HTML, want) {
			t.Fatalf("purchase order lacks %q:\n%s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, "90.00 EGP") {
		t.Fatalf("purchase order prints the discounted subtotal as the subtotal:\n%s", got.HTML)
	}
}

// A printed purchase order carries both parties' tax numbers and the delivery
// address, and never the supplier's bank details.
func TestRenderDocument_PurchaseOrderNamesTaxNumbersAndDelivery(t *testing.T) {
	repo, svc := newRenderFixture(t)
	repo.Seed("Vendor", map[string]any{
		"id": "v-1", "tenant_id": "t1", "company_id": "c1", "name": "Delta Foods", "address": "9 Factory Road", "city": "Giza", "country": "Egypt",
		"tax_id": "444-555", "registration_number": "CR 9", "iban": "EG380019000500000000263180002",
	})
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "order_number": "PO-1", "supplier_id": "v-1", "currency": "EGP", "status": "approved",
		"shipping_address": map[string]any{"address": "Gate 4, North warehouse"},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "purchase_order", EntityID: "po-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Tax ID: 123-456", "Tax ID: 444-555", "Reg. No: CR 9", "9 Factory Road", "Giza, Egypt", "Deliver to", "Gate 4, North warehouse"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("purchase order lacks %q:\n%s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, "EG38") {
		t.Error("the purchase order prints the supplier's IBAN")
	}
	invoice, err := svc.RenderDocument(ctx, types.RenderDocumentRequest{Category: "invoice", EntityID: "inv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(invoice.HTML, "Deliver to") {
		t.Error("an invoice prints a delivery address")
	}
}
