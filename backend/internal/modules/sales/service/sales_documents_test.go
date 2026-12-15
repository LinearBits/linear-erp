package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSalesDocumentCustomerNameUsesScopedCustomer(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "customer-1", "tenant_id": "tenant-1", "company_id": "company-1", "full_name": "Known Customer",
	})
	port := crud.NewCRUDPort(repo)
	name, err := salesDocumentCustomerName(context.Background(), port, "customer-1", "tenant-1", "company-1")
	if err != nil || name != "Known Customer" {
		t.Fatalf("scoped customer name = %q, %v", name, err)
	}
	if _, err := salesDocumentCustomerName(context.Background(), port, "customer-1", "tenant-1", "company-2"); err == nil {
		t.Fatal("cross-company customer accepted")
	}
	if _, err := salesDocumentCustomerName(context.Background(), port, "missing", "tenant-1", "company-1"); err == nil {
		t.Fatal("missing customer accepted")
	}
}

// flatTaxer taxes every line's net at rate percent.
func flatTaxer(rate float64) docpricing.Taxer {
	return func(_ context.Context, lines []docpricing.Line, nets []float64, _ bool) ([]plugincaps.LineTax, error) {
		out := make([]plugincaps.LineTax, len(lines))
		for i := range lines {
			out[i] = plugincaps.LineTax{Tax: nets[i] * rate / 100, Rate: rate}
		}
		return out, nil
	}
}

func TestPriceSalesDocument(t *testing.T) {
	doc := map[string]any{
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 12.5, "discount": 5},
			map[string]any{"product_id": "p2", "quantity": 1, "unit_price": 40, "discount": 25, "discount_type": "percent", "subtotal": 1},
		},
		"discount_amount": 10,
		"tax_amount":      99, // client figure: ignored
	}
	if err := priceSalesDocument(t.Context(), doc, docpricing.Pricing{Decimals: 2}, flatTaxer(10)); err != nil {
		t.Fatal(err)
	}
	// Lines: 25-5 = 20 and 30-10 = 30; subtotal 50-10 = 40, taxed at 10%
	// on the nets after the header discount (16 and 24): 1.60 + 2.40.
	if doc["subtotal"] != 40.0 || doc["tax_amount"] != 4.0 || doc["total"] != 44.0 {
		t.Fatalf("subtotal/tax/total = %v/%v/%v, want 40/4/44", doc["subtotal"], doc["tax_amount"], doc["total"])
	}
	items := doc["items"].([]map[string]any)
	if items[0]["subtotal"] != 20.0 || items[1]["subtotal"] != 30.0 || items[0]["tax_amount"] != 1.6 || items[1]["tax_amount"] != 2.4 {
		t.Fatalf("lines = %+v", items)
	}
}

func TestPriceSalesDocumentEmpty(t *testing.T) {
	doc := map[string]any{}
	if err := priceSalesDocument(t.Context(), doc, docpricing.Pricing{Decimals: 2}, flatTaxer(10)); err != nil {
		t.Fatal(err)
	}
	if doc["total"] != 0.0 || doc["tax_amount"] != 0.0 || len(doc["items"].([]map[string]any)) != 0 {
		t.Fatalf("empty document = %+v", doc)
	}
}

func TestPriceSalesDocumentRejects(t *testing.T) {
	line := func(fields map[string]any) map[string]any {
		out := map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}
		for k, v := range fields {
			out[k] = v
		}
		return out
	}
	cases := map[string]map[string]any{
		"no product":              {"items": []any{line(map[string]any{"product_id": " "})}},
		"zero quantity":           {"items": []any{line(map[string]any{"quantity": 0})}},
		"negative price":          {"items": []any{line(map[string]any{"unit_price": -1})}},
		"discount over line":      {"items": []any{line(map[string]any{"discount": 11})}},
		"percent over 100":        {"items": []any{line(map[string]any{"discount": 101, "discount_type": "percent"})}},
		"unknown discount":        {"items": []any{line(map[string]any{"discount": 1, "discount_type": "bogus"})}},
		"header discount":         {"items": []any{line(nil)}, "discount_amount": 11},
		"invalid header discount": {"items": []any{line(nil)}, "discount_amount": "NaN"},
		"not lines":               {"items": "nope"},
	}
	for name, doc := range cases {
		if err := priceSalesDocument(t.Context(), doc, docpricing.Pricing{Decimals: 2}, flatTaxer(10)); err == nil {
			t.Errorf("%s: priced %+v", name, doc)
		}
	}
	unavailable := func(context.Context, []docpricing.Line, []float64, bool) ([]plugincaps.LineTax, error) {
		return nil, apperr.ServiceUnavailable("tax down")
	}
	if err := priceSalesDocument(t.Context(), map[string]any{"items": []any{line(nil)}}, docpricing.Pricing{Decimals: 2}, unavailable); err == nil {
		t.Error("priced without the tax engine")
	}
}

// Document lines are taxed from their product's (or variant's) tax settings
// by the tax engine.
func TestSalesDocumentLineTaxes(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	for _, row := range []map[string]any{
		{"id": "p-std", "name": "Std"},
		{"id": "p-own", "name": "Own", "tax_rate": 5.0},
		{"id": "p-ex", "name": "Exempt", "tax_category": "exempt"},
	} {
		row["tenant_id"], row["company_id"] = "tenant-test", "company-test"
		mock.Seed("Product", row)
	}
	mock.Seed("ProductVariant", map[string]any{"id": "v-zero", "product_id": "p-std", "tenant_id": "tenant-test", "company_id": "company-test", "tax_rate": 0.0})
	mock.Seed("ProductVariant", map[string]any{"id": "v-plain", "product_id": "p-own", "tenant_id": "tenant-test", "company_id": "company-test"})
	mock.Seed("TaxRule", map[string]any{"id": "vat", "tenant_id": "tenant-test", "company_id": "company-test", "rate": 14.0, "status": "active"})
	port := crud.NewCRUDPort(mock)
	taxer := docpricing.CatalogTaxer(plugincaps.NewCRUDCatalogLookup(port), mockTaxPort{repo: port})
	lines := []docpricing.Line{
		{ProductID: "p-std"}, {ProductID: "p-own"}, {ProductID: "p-ex"},
		{ProductID: "p-std", VariantID: "v-zero"}, {ProductID: "p-own", VariantID: "v-plain"},
	}
	taxes, err := taxer(t.Context(), lines, []float64{100, 100, 100, 100, 100}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{14, 5, 0, 0, 5}
	for i, w := range want {
		if taxes[i].Tax != w {
			t.Fatalf("line %d tax = %v, want %v (all %+v)", i, taxes[i].Tax, w, taxes)
		}
	}
	if _, err := taxer(t.Context(), []docpricing.Line{{ProductID: "gone"}}, []float64{1}, false); err == nil {
		t.Fatal("taxed a line of an unknown product")
	}
}

func TestSalesDocumentTransitions(t *testing.T) {
	allowed := [][3]string{
		{"q", "draft", "sent"}, {"q", "sent", "accepted"}, {"q", "accepted", "cancelled"}, {"q", "sent", "sent"},
		{"o", "pending", "confirmed"}, {"o", "confirmed", "processing"}, {"o", "processing", "cancelled"},
	}
	refused := [][3]string{
		{"q", "draft", "converted"}, {"q", "accepted", "converted"}, {"q", "accepted", "draft"}, {"q", "converted", "cancelled"},
		{"q", "cancelled", "draft"}, {"o", "confirmed", "pending"}, {"o", "confirmed", "invoiced"}, {"o", "processing", "invoiced"},
		{"o", "cancelled", "pending"}, {"o", "pending", "shipped"},
	}
	doc := func(kind string) salesDocument {
		if kind == "q" {
			return quotationDocument
		}
		return salesOrderDocument
	}
	for _, c := range allowed {
		if err := doc(c[0]).checkTransition(c[1], c[2]); err != nil {
			t.Errorf("%s %s -> %s: %v", c[0], c[1], c[2], err)
		}
	}
	for _, c := range refused {
		if err := doc(c[0]).checkTransition(c[1], c[2]); err == nil {
			t.Errorf("%s %s -> %s allowed", c[0], c[1], c[2])
		}
	}
}

// convertQuotationFixture is an accepted quotation of company c1 (base
// currency EGP) in the given currency.
func convertQuotationFixture(t *testing.T, currency string) (*DefaultService, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada"})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Bolt"})
	repo.Seed("Quotation", map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "status": quotationAccepted, "quotation_number": "QT-000001",
		"customer_id": "cust-1", "customer_name": "Ada", "currency": currency, "discount_amount": 0.0,
		"terms": "50% advance",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0}},
	})
	port := crud.NewCRUDPort(repo)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: port, Registry: salesTestRegistry(port), EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}), newMockSaleStore(repo))
	svc.deps.Registry.Register(plugincaps.CapTaxCalculation, mockZeroTaxPort{})
	return svc, repo, testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
}

// sales_orders has no currency column: an order is in the company's currency,
// and a write that names one is refused by the entity repository.
func TestConvertQuotationRaisesTheOrderInTheCompanyCurrency(t *testing.T) {
	svc, repo, ctx := convertQuotationFixture(t, "egp")
	out, err := svc.ConvertQuotation(ctx, ConvertQuotationRequest{QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	order, err := repo.Get(ctx, "SalesOrder", out.SalesOrderID)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := order["currency"]; has {
		t.Fatalf("the order was written with a currency: %+v", order)
	}
	if order["quotation_id"] != "q-1" || order["status"] != salesOrderPending || order["total"] != 20.0 || order["terms_and_conditions"] != "50% advance" || out.OrderNumber == "" {
		t.Fatalf("order = %+v, result = %+v", order, out)
	}
	quotation, _ := repo.Get(ctx, "Quotation", "q-1")
	if quotation["status"] != quotationConverted || quotation["sales_order_id"] != out.SalesOrderID {
		t.Fatalf("quotation = %+v", quotation)
	}
	again, err := svc.ConvertQuotation(ctx, ConvertQuotationRequest{QuotationID: "q-1"})
	if err != nil || again.SalesOrderID != out.SalesOrderID {
		t.Fatalf("replay = %+v, %v", again, err)
	}
}

func TestConvertQuotationRefusesAnotherCurrency(t *testing.T) {
	svc, repo, ctx := convertQuotationFixture(t, "USD")
	_, err := svc.ConvertQuotation(ctx, ConvertQuotationRequest{QuotationID: "q-1"})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("err = %v, want a validation refusal", err)
	}
	orders, _, _ := crud.NewCRUDPort(repo).List(ctx, "SalesOrder", map[string]any{}, 10, 0)
	quotation, _ := repo.Get(ctx, "Quotation", "q-1")
	if len(orders) != 0 || quotation["status"] != quotationAccepted {
		t.Fatalf("orders = %+v, quotation = %+v", orders, quotation)
	}
}

// An accepted quotation's lines and prices are fixed. A client that reads it
// and saves it back with a new note sends them unchanged: that save goes
// through, and one that changes a priced field is still refused.
func TestSalesDocumentUpdateAcceptsTheStoredRecordOnceFixed(t *testing.T) {
	svc, repo, ctx := convertQuotationFixture(t, "EGP")
	record := map[string]any{
		"id": "q-1", "status": quotationAccepted, "customer_id": "cust-1", "customer_name": "Ada", "currency": "EGP",
		"discount_amount": 0.0, "items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0}},
		"notes": "Deliver before noon",
	}
	if _, err := svc.quotations.Update(ctx, "q-1", record); err != nil {
		t.Fatalf("saving the stored quotation with a note: %v", err)
	}
	stored, err := repo.Get(ctx, "Quotation", "q-1")
	if err != nil || stored["notes"] != "Deliver before noon" || stored["status"] != quotationAccepted {
		t.Fatalf("quotation = %+v, err = %v", stored, err)
	}
	for name, patch := range map[string]map[string]any{
		"another quantity": {"items": []any{map[string]any{"product_id": "p1", "quantity": 3.0, "unit_price": 10.0}}},
		"another customer": {"customer_id": "cust-2"},
		"a discount":       {"discount_amount": 5.0},
		"changed terms":    {"terms": "100% advance"},
	} {
		if _, err := svc.quotations.Update(ctx, "q-1", patch); !apperr.IsBadRequest(err) {
			t.Errorf("%s: err = %v, want a validation refusal", name, err)
		}
	}
}

func TestSalesDocumentTransitionRequiresLinesAndCurrentQuotation(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		doc                  salesDocument
		from, to, validUntil string
		withItems, wantError bool
	}{
		{"empty quote", quotationDocument, "draft", "sent", "", false, true},
		{"empty order", salesOrderDocument, "pending", "confirmed", "", false, true},
		{"expired quote", quotationDocument, "sent", "accepted", "2026-12-01", true, true},
		{"valid through today", quotationDocument, "sent", "accepted", "2026-12-02", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
			row := map[string]any{"id": "doc-1", "tenant_id": "t1", "company_id": "c1", "status": tt.from, "valid_until": tt.validUntil}
			if tt.withItems {
				row["items"] = []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}}
			}
			mock.Seed(tt.doc.entity, row)
			hooks := salesDocumentHooks{doc: tt.doc, deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Clock: pluginkit.FixedClock{
				Fixed: time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC),
			}}}
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			if err := hooks.normalizeUpdate(ctx, "doc-1", map[string]any{"status": tt.to}); (err != nil) != tt.wantError {
				t.Fatalf("transition returned %v, want error %v", err, tt.wantError)
			}
		})
	}
}

// Lines are named from the catalog, and a product sold in variants needs the
// variant, one of its own.
func TestCheckSalesDocumentLines(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	for _, row := range []map[string]any{
		{"id": "p-plain", "name": "Plain"}, {"id": "p-sized", "name": "Shirt"}, {"id": "p-other", "name": "Other"},
	} {
		row["tenant_id"], row["company_id"] = "tenant-test", "company-test"
		mock.Seed("Product", row)
	}
	mock.Seed("ProductVariant", map[string]any{"id": "v-m", "product_id": "p-sized", "name": "M", "is_active": true, "tenant_id": "tenant-test", "company_id": "company-test"})
	catalog := plugincaps.NewCRUDCatalogLookup(crud.NewCRUDPort(mock))
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "u1", "admin")
	doc := map[string]any{"items": []any{
		map[string]any{"product_id": "p-plain"},
		map[string]any{"product_id": "p-sized", "product_variant_id": "v-m"},
		map[string]any{"product_id": "p-plain", "product_name": "Kept"},
	}}
	if err := checkSalesDocumentLines(ctx, catalog, doc); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, item := range conv.ExtractItems(doc["items"]) {
		names = append(names, conv.AsString(item.(map[string]any)["product_name"]))
	}
	if strings.Join(names, ",") != "Plain,Shirt - M,Kept" {
		t.Fatalf("names = %v", names)
	}
	for _, line := range []map[string]any{
		{"product_id": "p-sized"},
		{"product_id": "p-other", "product_variant_id": "v-m"},
		{"product_id": "gone"},
	} {
		if err := checkSalesDocumentLines(ctx, catalog, map[string]any{"items": []any{line}}); err == nil {
			t.Fatalf("accepted %v", line)
		}
	}
}

// A quotation or order for a tax-exempt customer is priced with no tax.
func TestSalesDocumentForTaxExemptCustomer(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "USD"})
	mock.Seed("Customer", map[string]any{"id": "cust-exempt", "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Embassy", "tax_exempt": true})
	h := salesDocumentHooks{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock)}, taxer: flatTaxer(10)}
	doc := map[string]any{"customer_id": "cust-exempt", "items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0}}}
	if err := h.price(t.Context(), "company-test", doc); err != nil {
		t.Fatal(err)
	}
	if doc["tax_amount"] != 0.0 || doc["total"] != 100.0 {
		t.Fatalf("tax/total = %v/%v, want 0/100", doc["tax_amount"], doc["total"])
	}
	doc["customer_id"] = "someone-else"
	if err := h.price(t.Context(), "company-test", doc); err != nil {
		t.Fatal(err)
	}
	if doc["tax_amount"] != 10.0 || doc["total"] != 110.0 {
		t.Fatalf("regular tax/total = %v/%v, want 10/110", doc["tax_amount"], doc["total"])
	}
}

// An order raised from a quotation is cancelled, not deleted: the converted
// quotation points at it and cannot go back.
func TestConvertedOrderCannotBeDeleted(t *testing.T) {
	svc, repo, ctx := convertQuotationFixture(t, "EGP")
	out, err := svc.ConvertQuotation(ctx, ConvertQuotationRequest{QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.salesOrders.Delete(ctx, out.SalesOrderID); err == nil || !strings.Contains(err.Error(), "cancel it instead") {
		t.Fatalf("delete err = %v, want a refusal", err)
	}
	if order, err := repo.Get(ctx, "SalesOrder", out.SalesOrderID); err != nil || order == nil {
		t.Fatalf("the order is gone: %v", err)
	}
}
