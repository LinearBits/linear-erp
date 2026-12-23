package service

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPurchaseOrderLineNet(t *testing.T) {
	cases := []struct {
		item map[string]any
		want float64
	}{
		{map[string]any{"quantity": 2.0, "unit_price": 10.0, "discount_amount": 2.0}, 18},
		// A client line_total is never trusted, above or below the line's terms.
		{map[string]any{"quantity": 2.0, "unit_price": 10.0, "line_total": 500.0, "discount_amount": 1.0}, 19},
		{map[string]any{"quantity": 2.0, "unit_price": 10.0, "line_total": 1.0}, 20},
		{map[string]any{"quantity": 3.0, "unit_price": 5.0}, 15},
		{map[string]any{"quantity": 1.0, "unit_price": 5.0, "discount_amount": 9.0}, 0},
	}
	for _, tc := range cases {
		if got := purchaseOrderLineNet(tc.item, 2); got != tc.want {
			t.Fatalf("lineNet(%v) = %v, want %v", tc.item, got, tc.want)
		}
	}
}

type stalePurchaseOrderPort struct{ plugincaps.CRUDPort }

func (p stalePurchaseOrderPort) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "PurchaseOrder" {
		return map[string]any{"id": id, "status": "draft"}, nil
	}
	return p.CRUDPort.Get(ctx, entity, id)
}

func TestPurchaseOrderDeleteUsesLockedStatus(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "approved",
	})
	hooks := purchaseOrderHooks{port: stalePurchaseOrderPort{CRUDPort: crud.NewCRUDPort(repo)}}
	po, err := hooks.parent(ctx, "po-1")
	if err != nil || po["status"] != "approved" {
		t.Fatalf("locked purchase order status = %v, err = %v", po["status"], err)
	}
	if err := hooks.beforeOrderDelete(ctx, "po-1"); err == nil {
		t.Fatal("approved purchase order deletion must use its locked status")
	}
}

func TestCancelledPurchaseOrderCannotBeDeleted(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "cancelled",
	})
	hooks := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	if err := hooks.beforeOrderDelete(ctx, "po-1"); err == nil {
		t.Fatal("cancelled purchase order was deletable")
	}
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft",
	})
	if err := hooks.beforeOrderDelete(ctx, "po-1"); err != nil {
		t.Fatalf("draft purchase order was not deletable: %v", err)
	}
}

func TestNormalizeLine(t *testing.T) {
	cases := []struct {
		line    map[string]any
		wantErr string
	}{
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 2.0}, ""},
		{map[string]any{"quantity": 1.0, "unit_price": 2.0}, "needs a product"},
		{map[string]any{"product_id": "p", "quantity": 0.0, "unit_price": 2.0}, "quantity must be greater than zero"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": -2.0}, "unit price cannot be negative"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": "unknown"}, "unit price must be a finite number"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": math.Inf(1)}, "unit price must be a finite number"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 2.0, "discount_amount": "unknown"}, "discount must be a finite number"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 2.0, "discount_amount": math.NaN()}, "discount must be a finite number"},
		{map[string]any{"product_id": "p", "quantity": 1e308, "unit_price": 1e308}, "amount exceeds the supported range"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 2.0, "discount_amount": 3.0}, "discount must be between"},
		{map[string]any{"product_id": "p", "quantity": 0.00001, "unit_price": 2.0}, "quantity supports at most four decimal places"},
		{map[string]any{"product_id": "p", "quantity": 10000000000.0, "unit_price": 0.0}, "quantity supports at most four decimal places"},
		{map[string]any{"product_id": "p", "quantity": 10000.0, "unit_price": 0.00001}, "unit price supports at most four decimal places"},
		{map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 2.0, "discount_amount": 0.00001}, "discount supports at most four decimal places"},
		{map[string]any{"product_id": "p", "quantity": 1000000.0, "unit_price": 1000000.0}, "line total exceeds the supported range"},
	}
	for _, tc := range cases {
		err := normalizeLine(tc.line, 2)
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
			t.Fatalf("normalizeLine(%v) = %v, want %q", tc.line, err, tc.wantErr)
		}
	}
}

func TestPurchaseOrderOrderableRejectsInvalidStoredLine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrderItem", map[string]any{
		"id": "line-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1",
		"product_id": "p1", "quantity": 2.0, "unit_price": "unknown",
	})
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD", "supplier_id": "supplier-1",
	})
	svc := &DomainService{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}}
	po := map[string]any{"id": "po-1", "currency": "USD", "supplier_id": "supplier-1"}
	if _, err := svc.checkOrderable(ctx, po); err == nil || !strings.Contains(err.Error(), "unit price") {
		t.Fatalf("invalid stored line was accepted: %v", err)
	}
	hooks := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	if err := hooks.writeTotals(ctx, po, []map[string]any{{"product_id": "p1", "quantity": 2.0, "unit_price": "unknown"}}); err == nil || !strings.Contains(err.Error(), "unit price") {
		t.Fatalf("invalid line was included in totals: %v", err)
	}
	if err := hooks.normalizeOrderUpdate(ctx, "po-1", map[string]any{"discount_total": 1.0}); err == nil || !strings.Contains(err.Error(), "unit price") {
		t.Fatalf("header update recalculated an invalid line: %v", err)
	}
}

func TestPurchaseOrderHooks_DeriveTotalsAndFreezeApprovedOrders(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product",
		map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"},
		map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1"})
	port := crud.NewCRUDPort(repo)
	h := purchaseOrderHooks{
		port:   port,
		number: func(context.Context, string, string) (string, error) { return "PO-000001", nil },
	}

	header := map[string]any{"order_number": "typed-by-client", "discount_total": 5.0, "tax_total": 2.0, "subtotal": 999.0, "total": 999999.0}
	if err := h.normalizeOrderCreate(ctx, header); err != nil {
		t.Fatal(err)
	}
	if header["order_number"] != "PO-000001" {
		t.Fatalf("order_number = %v, want the server-allocated number", header["order_number"])
	}
	if header["subtotal"] != 0.0 || header["total"] != 0.0 || header["tax_total"] != 0.0 {
		t.Fatalf("a new order's totals come from its (no) lines: %v/%v tax=%v", header["subtotal"], header["total"], header["tax_total"])
	}
	header["id"], header["tenant_id"], header["company_id"] = "po1", "t1", "c1"
	repo.Seed("PurchaseOrder", header)
	if err := h.normalizeOrderUpdate(ctx, "po1", map[string]any{"order_number": "PO-OVERRIDE"}); err == nil {
		t.Fatal("draft order accepted a client-edited order number")
	}
	if err := h.normalizeOrderUpdate(ctx, "po1", map[string]any{"order_number": "PO-000001"}); err != nil {
		t.Fatalf("unchanged order number was rejected: %v", err)
	}

	for _, it := range []map[string]any{
		{"id": "l1", "purchase_order_id": "po1", "product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "line_total": 1.0, "received_quantity": 2.0},
		{"id": "l2", "purchase_order_id": "po1", "product_id": "p2", "quantity": 1.0, "unit_price": 30.0},
	} {
		if err := h.normalizeLineCreate(ctx, it); err != nil {
			t.Fatal(err)
		}
		if it["received_quantity"] != 0.0 {
			t.Fatal("a new line starts with nothing received")
		}
		it["tenant_id"], it["company_id"] = "t1", "c1"
		repo.Seed("PurchaseOrderItem", it)
		if err := h.afterLineCreate(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	po, _ := port.Get(ctx, "PurchaseOrder", "po1")
	if conv.ToFloat64(po["subtotal"]) != 45 || conv.ToFloat64(po["total"]) != 45 || conv.ToFloat64(po["tax_total"]) != 0 {
		t.Fatalf("subtotal/total/tax = %v/%v/%v, want 45/45/0", po["subtotal"], po["total"], po["tax_total"])
	}
	if err := h.normalizeOrderUpdate(ctx, "po1", map[string]any{"currency": "KWD"}); err == nil || !strings.Contains(err.Error(), "currency cannot change after lines") {
		t.Fatalf("currency change with priced lines = %v", err)
	}

	// A line patch re-derives its line_total; a header patch its totals.
	linePatch := map[string]any{"quantity": 3.0, "line_total": 5.0}
	if err := h.normalizeLineUpdate(ctx, "l2", linePatch); err != nil || linePatch["line_total"] != 90.0 {
		t.Fatalf("line patch = %v (%v)", linePatch, err)
	}
	patch := map[string]any{"tax_total": 4.0, "total": 1.0}
	if err := h.normalizeOrderUpdate(ctx, "po1", patch); err != nil {
		t.Fatal(err)
	}
	if patch["subtotal"] != 45.0 || patch["total"] != 45.0 || patch["tax_total"] != 0.0 {
		t.Fatalf("patched totals = %v/%v tax=%v, want 45/45/0", patch["subtotal"], patch["total"], patch["tax_total"])
	}

	if _, err := port.Update(ctx, "PurchaseOrder", "po1", map[string]any{"status": "approved"}); err != nil {
		t.Fatal(err)
	}
	if err := h.normalizeLineUpdate(ctx, "l1", map[string]any{"quantity": 9.0}); err == nil {
		t.Fatal("an approved PO line must not change quantity")
	}
	if err := h.normalizeLineUpdate(ctx, "l1", map[string]any{"tax_amount": 4.0}); err == nil {
		t.Fatal("an approved PO line must not change tax")
	}
	if err := h.normalizeLineUpdate(ctx, "l1", map[string]any{"quantity": 2.0, "description": "renamed"}); err != nil {
		t.Fatalf("echoed values must pass: %v", err)
	}
	if err := h.normalizeLineCreate(ctx, map[string]any{"purchase_order_id": "po1", "product_id": "p3", "quantity": 1.0}); err == nil {
		t.Fatal("lines must not be added to an approved PO")
	}
	if err := h.beforeLineDelete(ctx, "l2"); err == nil {
		t.Fatal("lines must not be removed from an approved PO")
	}
	if err := h.normalizeOrderUpdate(ctx, "po1", map[string]any{"supplier_id": "other"}); err == nil {
		t.Fatal("an approved PO's supplier must not change")
	}
	echo := map[string]any{"discount_total": 5.0, "tax_total": 0.0, "total": 123.0, "notes": "call first"}
	if err := h.normalizeOrderUpdate(ctx, "po1", echo); err != nil {
		t.Fatalf("an echoing form edit of an approved PO must pass: %v", err)
	}
	if _, ok := echo["total"]; ok {
		t.Fatal("an approved PO keeps its approved totals")
	}
	if err := h.beforeOrderDelete(ctx, "po1"); err == nil {
		t.Fatal("an approved PO must not be deleted")
	}
}

// A yen order prices its lines in whole yen.
func TestPurchaseOrderLineNetInTheOrderCurrency(t *testing.T) {
	if got := purchaseOrderLineNet(map[string]any{"quantity": 3.0, "unit_price": 33.4}, 0); got != 100 {
		t.Fatalf("yen line net = %v, want 100", got)
	}
	if err := normalizeLine(map[string]any{"product_id": "p", "quantity": 1.0, "unit_price": 10.0, "discount_amount": 10.4}, 0); err != nil {
		t.Fatalf("a 10.4 yen discount rounds to the 10 yen line: %v", err)
	}
}

type stubPOTax struct {
	rate float64
}

func (stubPOTax) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (s stubPOTax) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, l := range lines {
		out[i] = plugincaps.LineTax{Tax: l.Net * s.rate, Rate: s.rate * 100}
	}
	return out, nil
}
func (stubPOTax) TaxRates(context.Context) (plugincaps.TaxRateTable, error) {
	return plugincaps.TaxRateTable{}, nil
}
func (stubPOTax) EvaluateDocumentLines(context.Context, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (stubPOTax) FinalizeDocumentTax(context.Context, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (stubPOTax) PersistTaxEntriesForOrder(context.Context, string, string, []map[string]any) error {
	return nil
}
func (stubPOTax) VoidTaxEntriesForEntity(context.Context, string, string, string) error { return nil }

func TestPurchaseOrderTaxFromEngine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo), tax: stubPOTax{rate: 0.1}}
	items := []map[string]any{
		{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0},
	}
	got, _, err := h.purchaseOrderTax(ctx, map[string]any{"currency": "USD"}, items, 2, false)
	if err != nil || got != 2 {
		t.Fatalf("tax = %v (%v), want 2", got, err)
	}
	po := map[string]any{"discount_total": 0.0, "tax_total": 99.0}
	sub, total := purchaseOrderTotals(po, items, 2, got, false)
	if sub != 20 || total != 22 {
		t.Fatalf("subtotal/total = %v/%v, want 20/22", sub, total)
	}
}

// A supplier that is exempt or not registered for tax charges none, and
// moving a draft to another supplier prices it as that one charges.
func TestPurchaseOrderTaxFollowsTheSupplier(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor",
		map[string]any{"id": "v-tax", "name": "Taxed", "tax_treatment": "standard"},
		map[string]any{"id": "v-exempt", "name": "Exempt", "tax_treatment": "exempt"},
		map[string]any{"id": "v-small", "name": "Small", "tax_treatment": "not_registered"})
	repo.Seed("PurchaseOrder", map[string]any{"id": "po-1", "tenant_id": "t1", "company_id": "c1", "supplier_id": "v-tax", "status": "draft", "currency": "USD"})
	repo.Seed("PurchaseOrderItem", map[string]any{"id": "poi-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "product_id": "p1", "quantity": 2.0, "unit_price": 10.0})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo), tax: stubPOTax{rate: 0.1}}
	for supplier, want := range map[string]float64{"v-small": 20, "v-exempt": 20, "v-tax": 22} {
		if _, err := h.port.Update(ctx, "PurchaseOrder", "po-1", map[string]any{"supplier_id": "other"}); err != nil {
			t.Fatal(err)
		}
		patch := map[string]any{"supplier_id": supplier}
		if err := h.normalizeOrderUpdate(ctx, "po-1", patch); err != nil {
			t.Fatal(err)
		}
		if patch["total"] != want || patch["tax_total"] != want-20 {
			t.Errorf("%s: total %v tax %v, want %v", supplier, patch["total"], patch["tax_total"], want)
		}
	}
}

func TestPurchaseOrderTaxAfterHeaderDiscount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(testutil.NewMockEntityRepository()), tax: stubPOTax{rate: 0.14}}
	items := []map[string]any{
		{"product_id": "p1", "quantity": 12.0, "unit_price": 280.0, "discount_amount": 140.0},
		{"product_id": "p2", "quantity": 2.0, "unit_price": 24.2},
	}
	po := map[string]any{"currency": "EGP", "discount_total": 10.0}
	got, _, err := h.purchaseOrderTax(ctx, po, items, 2, false)
	if err != nil || got != 456.18 {
		t.Fatalf("tax = %v (%v), want 14%% of 3258.40 = 456.18", got, err)
	}
	sub, total := purchaseOrderTotals(po, items, 2, got, false)
	if sub != 3258.4 || total != 3714.58 {
		t.Fatalf("subtotal/total = %v/%v, want 3258.4/3714.58", sub, total)
	}
}

func TestPurchaseOrderWriteTotalsRejectsUnstorableAmounts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []map[string]any
		rate  float64
	}{
		{"line sum exceeds header range", []map[string]any{
			{"product_id": "p1", "quantity": 1.0, "unit_price": 6000000000.0},
			{"product_id": "p2", "quantity": 1.0, "unit_price": 6000000000.0},
		}, 0},
		{"tax engine returns NaN", []map[string]any{
			{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0},
		}, math.NaN()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
			po := map[string]any{"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD"}
			repo.Seed("PurchaseOrder", po)
			h := purchaseOrderHooks{port: crud.NewCRUDPort(repo), tax: stubPOTax{rate: tc.rate}}
			if err := h.writeTotals(ctx, po, tc.items); err == nil {
				t.Fatal("unstorable purchase order totals were accepted")
			}
			stored, err := repo.Get(ctx, "PurchaseOrder", "po-1")
			if err != nil || stored["total"] != nil {
				t.Fatalf("invalid totals were saved: %+v, %v", stored, err)
			}
		})
	}
}

type changingPurchaseOrderLinePort struct {
	plugincaps.CRUDPort
	lineReads int
	poLocks   int
}

func (p *changingPurchaseOrderLinePort) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "PurchaseOrderItem" && id == "line-1" {
		p.lineReads++
		price := 10.0
		if p.lineReads > 1 {
			price = 20.0
		}
		return map[string]any{
			"id": id, "purchase_order_id": "po-1", "product_id": "product-1",
			"quantity": 1.0, "unit_price": price,
		}, nil
	}
	return p.CRUDPort.Get(ctx, entity, id)
}

func (p *changingPurchaseOrderLinePort) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "PurchaseOrder" {
		p.poLocks++
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestPurchaseOrderLineUpdateReloadsAfterParentLock(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD",
	})
	port := &changingPurchaseOrderLinePort{CRUDPort: crud.NewCRUDPort(repo)}
	patch := map[string]any{"quantity": 2.0}
	if err := (purchaseOrderHooks{port: port}).normalizeLineUpdate(ctx, "line-1", patch); err != nil {
		t.Fatal(err)
	}
	if port.poLocks != 1 || port.lineReads != 2 {
		t.Fatalf("locks/line reads = %d/%d, want 1/2", port.poLocks, port.lineReads)
	}
	if patch["line_total"] != 40.0 {
		t.Fatalf("line total = %v, want 40 from the price after the order lock", patch["line_total"])
	}
}

func TestPurchaseOrderHooksRejectLifecycleAndReceiptEdits(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD",
	})
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-2", "tenant_id": "t1", "company_id": "c1", "status": "rejected", "currency": "USD",
	})
	port := &changingPurchaseOrderLinePort{CRUDPort: crud.NewCRUDPort(repo)}
	hooks := purchaseOrderHooks{
		port:   port,
		number: func(context.Context, string, string) (string, error) { return "PO-1", nil },
	}
	for _, patch := range []map[string]any{
		{"status": "approved"},
		{"approved_at": "2026-10-05T00:00:00Z"},
		{"approved_by": "user-1"},
	} {
		if err := hooks.normalizeOrderUpdate(ctx, "po-1", patch); err == nil {
			t.Fatalf("generic order update accepted lifecycle patch: %v", patch)
		}
	}
	for _, field := range []string{"approved_at", "approved_by"} {
		if err := hooks.normalizeOrderCreate(ctx, map[string]any{
			"currency": "USD", field: "forged",
		}); err == nil {
			t.Fatalf("order creation accepted %s", field)
		}
	}
	echo := map[string]any{"status": "draft"}
	if err := hooks.normalizeOrderUpdate(ctx, "po-1", echo); err != nil {
		t.Fatal(err)
	}
	if _, present := echo["status"]; present {
		t.Fatalf("unchanged status should be removed from the patch: %v", echo)
	}
	rework := map[string]any{"status": "draft"}
	if err := hooks.normalizeOrderUpdate(ctx, "po-2", rework); err != nil || rework["status"] != "draft" {
		t.Fatalf("rejected order rework = %v, patch %v", err, rework)
	}
	if err := hooks.normalizeLineUpdate(ctx, "line-1", map[string]any{"received_quantity": 1.0}); err == nil {
		t.Fatal("generic line update accepted received_quantity")
	}
	lineEcho := map[string]any{"received_quantity": 0.0}
	if err := hooks.normalizeLineUpdate(ctx, "line-1", lineEcho); err != nil {
		t.Fatal(err)
	}
	if _, present := lineEcho["received_quantity"]; present {
		t.Fatalf("unchanged received quantity should be removed from the patch: %v", lineEcho)
	}
}

// A line's product must be one receiving can post stock for.
func TestPurchaseOrderLinesNeedAnOrderableProduct(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("PurchaseOrder", map[string]any{"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD"})
	repo.Seed("Product",
		map[string]any{"id": "ok", "tenant_id": "t1", "company_id": "c1", "name": "Tea", "is_active": true, "is_purchasable": true},
		map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "name": "Old tea", "archived": true},
		map[string]any{"id": "off", "tenant_id": "t1", "company_id": "c1", "name": "Off tea", "is_active": false},
		map[string]any{"id": "sale", "tenant_id": "t1", "company_id": "c1", "name": "Sale tea", "is_purchasable": false})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	for product, want := range map[string]string{
		"ok": "", "old": "archived", "off": "inactive", "sale": "not purchasable", "missing": "was not found",
	} {
		line := map[string]any{"purchase_order_id": "po-1", "product_id": product, "quantity": 1.0, "unit_price": 2.0}
		err := h.normalizeLineCreate(ctx, line)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s: err = %v, want %q", product, err, want)
		}
		if want == "" && line["description"] != "Tea" {
			t.Fatalf("a line without a description is named after its product: %#v", line["description"])
		}
	}
}

func TestPurchaseOrderLinesNeedAValidVariantForTheProduct(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{"id": "po", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "tea", "tenant_id": "t1", "company_id": "c1", "name": "Tea"})
	repo.Seed("ProductVariant",
		map[string]any{"id": "green", "tenant_id": "t1", "company_id": "c1", "product_id": "tea", "is_active": true},
		map[string]any{"id": "mint", "tenant_id": "t1", "company_id": "c1", "product_id": "tea", "is_active": false},
		map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "product_id": "tea", "archived": true},
		map[string]any{"id": "espresso", "tenant_id": "t1", "company_id": "c1", "product_id": "coffee", "is_active": true})
	hooks := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	line := map[string]any{"id": "l", "purchase_order_id": "po", "product_id": "tea", "quantity": 1.0, "unit_price": 2.0}
	for _, variant := range []string{"", "missing", "mint", "old", "espresso", "green"} {
		line["product_variant_id"] = variant
		if err := hooks.normalizeLineCreate(ctx, line); (variant == "green") != (err == nil) {
			t.Fatalf("variant %q: err=%v", variant, err)
		}
	}
	line["tenant_id"], line["company_id"] = "t1", "c1"
	repo.Seed("PurchaseOrderItem", line)
	if err := hooks.normalizeLineUpdate(ctx, "l", map[string]any{"product_variant_id": "espresso"}); err == nil {
		t.Fatal("a variant-only update accepted a variant from another product")
	}
}

// stubPOCatalog serves product rows for the catalog taxer; without rows of
// its own it returns a bare row (no tax settings) for each requested id.
type stubPOCatalog struct {
	plugincaps.CatalogLookupPort
	products []map[string]any
}

func (s stubPOCatalog) ListProductRecords(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if s.products != nil {
		return s.products, int64(len(s.products)), nil
	}
	var rows []map[string]any
	if in, ok := filters["id"].(map[string]any); ok {
		ids, _ := in["$in"].([]string)
		for _, id := range ids {
			rows = append(rows, map[string]any{"id": id})
		}
	}
	return rows, int64(len(rows)), nil
}

func (s stubPOCatalog) ListVariantRecords(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

// exemptAwarePOTax charges rate on every line except tax-exempt ones.
type exemptAwarePOTax struct{ stubPOTax }

func (s exemptAwarePOTax) LineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out, _ := s.stubPOTax.LineTaxes(ctx, lines)
	for i, l := range lines {
		if l.TaxCategory == plugincaps.TaxCategoryExempt {
			out[i] = plugincaps.LineTax{}
		}
	}
	return out, nil
}

func TestPurchaseOrderTaxSkipsExemptProducts(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	h := purchaseOrderHooks{
		port: crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		tax:  exemptAwarePOTax{stubPOTax{rate: 0.14}},
		catalog: stubPOCatalog{products: []map[string]any{
			{"id": "knife"},
			{"id": "jar", "tax_category": "exempt"},
		}},
	}
	items := []map[string]any{
		{"product_id": "knife", "quantity": 20.0, "unit_price": 250.0},
		{"product_id": "jar", "quantity": 10.0, "unit_price": 120.0},
	}
	got, _, err := h.purchaseOrderTax(ctx, map[string]any{"currency": "EGP"}, items, 2, false)
	if err != nil || got != 700 {
		t.Fatalf("tax = %v (%v), want 14%% of the knives only = 700", got, err)
	}
}

// A printed or emailed order shows each line's tax, and the lines add up to
// the order's tax total.
func TestPurchaseOrderRefreshTotalsStoresLineTaxes(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("PurchaseOrder", map[string]any{"id": "po1", "tenant_id": "t1", "company_id": "c1", "status": "draft", "currency": "USD", "discount_total": 0.0})
	repo.Seed("PurchaseOrderItem",
		map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po1", "product_id": "p1", "quantity": 20.0, "unit_price": 250.0, "tax_amount": 0.0},
		map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po1", "product_id": "p2", "quantity": 100.0, "unit_price": 30.0, "tax_amount": 0.0})
	port := crud.NewCRUDPort(repo)
	h := purchaseOrderHooks{port: port, tax: stubPOTax{rate: 0.14}}
	if err := h.refreshTotals(ctx, "po1"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]float64{"l1": 700, "l2": 420} {
		line, err := port.Get(ctx, "PurchaseOrderItem", id)
		if err != nil {
			t.Fatal(err)
		}
		if got := conv.ToFloat64(line["tax_amount"]); got != want {
			t.Fatalf("%s tax_amount = %v, want %v", id, got, want)
		}
	}
}

// A submitted order is what its approvers decide on: the routing chose them
// by its total. Its lines, prices and supplier stay as submitted until it is
// approved, or rejected and reworked.
func TestSubmittedPurchaseOrderIsFrozen(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "submitted", "supplier_id": "v-1", "currency": "USD",
	})
	repo.Seed("PurchaseOrderItem", map[string]any{
		"id": "li-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "product_id": "p1",
		"quantity": 5.0, "unit_price": 100.0,
	})
	hooks := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	if err := hooks.normalizeLineUpdate(ctx, "li-1", map[string]any{"quantity": 10000.0}); err == nil {
		t.Fatal("a submitted order's line quantity changed")
	}
	if err := hooks.normalizeLineCreate(ctx, map[string]any{"purchase_order_id": "po-1", "product_id": "p2", "quantity": 1.0, "unit_price": 1.0}); err == nil {
		t.Fatal("a line was added to a submitted order")
	}
	if err := hooks.beforeLineDelete(ctx, "li-1"); err == nil {
		t.Fatal("a line was removed from a submitted order")
	}
	if err := hooks.normalizeOrderUpdate(ctx, "po-1", map[string]any{"supplier_id": "v-2"}); err == nil {
		t.Fatal("a submitted order's supplier changed")
	}
	if err := hooks.normalizeOrderUpdate(ctx, "po-1", map[string]any{"notes": "call before delivery"}); err != nil {
		t.Fatalf("a submitted order's notes: %v", err)
	}
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "rejected", "supplier_id": "v-1", "currency": "USD",
	})
	if err := hooks.normalizeOrderUpdate(ctx, "po-1", map[string]any{"supplier_id": "v-2"}); err != nil {
		t.Fatalf("a rejected order is reworked: %v", err)
	}
}

// Receiving only takes goods into stock: a product that keeps none (a
// service) could never be received, so it is not ordered.
func TestServiceProductsAreNotOrdered(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "svc", "name": "Cleaning", "track_inventory": false},
		map[string]any{"id": "flour", "name": "Flour", "track_inventory": true})
	port := crud.NewCRUDPort(repo)
	if err := requireOrderableProducts(ctx, port, []map[string]any{{"product_id": "svc"}}); err == nil || !strings.Contains(err.Error(), "keeps no stock") {
		t.Fatalf("a service was ordered: %v", err)
	}
	if err := requireOrderableProducts(ctx, port, []map[string]any{{"product_id": "flour"}}); err != nil {
		t.Fatalf("a stock product: %v", err)
	}
}
