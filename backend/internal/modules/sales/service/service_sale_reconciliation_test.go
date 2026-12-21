package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// cappedAuthPort caps the caller's manual discount like a cashier role.
type cappedAuthPort struct {
	permissiveAuthPort
	maxDiscount float64
}

type variantBatchLookup struct {
	plugincaps.CatalogLookupPort
	calls int
}

func (l *variantBatchLookup) ListVariantRecords(_ context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	l.calls++
	ids := filters["product_id"].(map[string]any)["$in"].([]string)
	if len(ids) > catalogLookupBatchSize {
		return nil, 0, fmt.Errorf("too many products in variant lookup: %d", len(ids))
	}
	rows := make([]map[string]any, 0, limit)
	for i := int(offset); i < min(int(offset+limit), len(ids)); i++ {
		rows = append(rows, map[string]any{"product_id": ids[i]})
	}
	return rows, 0, nil
}

func TestProductsWithVariantsChecksMoreThanOneCatalogBatch(t *testing.T) {
	lookup := &variantBatchLookup{}
	svc := &DefaultService{catalogLookup: lookup}
	ids := make(map[string]struct{})
	for i := range 501 {
		ids[fmt.Sprintf("p-%03d", i)] = struct{}{}
	}
	actual, err := svc.productsWithVariants(context.Background(), "tenant", "company", ids)
	if err != nil || len(actual) != len(ids) || lookup.calls < 2 {
		t.Fatalf("found %d variants in %d calls, err %v", len(actual), lookup.calls, err)
	}
}

func (c cappedAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{MaxDiscountPercent: c.maxDiscount}, nil
}

func reconcileFixture(t *testing.T, rates []float64, seed func(*testutil.MockEntityRepository)) (*DefaultService, context.Context, plugincaps.CRUDPort) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	seedBaseCurrency(mock, "tenant-test", "company-test")
	mock.Seed("Product", map[string]any{"id": "prod-a", "tenant_id": "tenant-test", "company_id": "company-test", "name": "A", "price": 100.0})
	mock.Seed("Product", map[string]any{"id": "prod-zero", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Zero", "price": 50.0, "tax_rate": 0.0})
	mock.Seed("Product", map[string]any{"id": "prod-5", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Five", "price": 100.0, "tax_rate": 5.0})
	mock.Seed("Warehouse", map[string]any{"id": "wh-1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Main", "status": "active"})
	mock.Seed("Warehouse", map[string]any{"id": "wh-2", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Back", "status": "active"})
	for i, r := range rates {
		mock.Seed("TaxRule", map[string]any{
			"id": []string{"tr-a", "tr-b", "tr-c"}[i], "tenant_id": "tenant-test", "company_id": "company-test",
			"rate": r, "status": "active",
		})
	}
	if seed != nil {
		seed(mock)
	}
	port := crud.NewCRUDPort(mock)
	svc, ok := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: port,
		Registry: salesTestRegistry(port),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(mock)).(*DefaultService)
	if !ok {
		t.Fatal("NewService did not return *DefaultService")
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "cashier",
	})
	svc.deps.Registry.Register(plugincaps.CapTaxCalculation, mockTaxPort{repo: port})
	svc.deps.Registry.Register(plugincaps.CapWorkflow, mockWorkflowPort{})
	return svc, ctx, port
}

type reconcileLine struct {
	product  string
	variant  string
	qty      float64
	discount float64
}

func reconcileParams(lines []reconcileLine, discount, tax float64, promos []map[string]any) saleParams {
	items := make([]types.ProcessSaleItem, 0, len(lines))
	prices := map[string]float64{"prod-a": 100, "prod-zero": 50, "prod-5": 100, "prod-t": 10, "prod-v": 10}
	subtotal := 0.0
	for _, l := range lines {
		items = append(items, types.ProcessSaleItem{
			ProductID: l.product, VariantID: l.variant, Quantity: l.qty,
			UnitPrice:     decimal.NewFromFloat(prices[l.product]),
			DiscountTotal: decimal.NewFromFloat(l.discount),
		})
		subtotal += prices[l.product] * l.qty
	}
	p := saleParams{
		SaleID: "sale-rec", TenantID: "tenant-test", CompanyID: "company-test", Items: items,
		Subtotal: decimal.NewFromFloat(subtotal), Tax: decimal.NewFromFloat(tax), Discount: decimal.NewFromFloat(discount),
		Total:         decimal.NewFromFloat(subtotal + tax - discount),
		PaymentMethod: "cash", WarehouseID: "wh-1", Now: time.Now(),
	}
	if promos != nil {
		raw, _ := json.Marshal(promos)
		p.AppliedPromos = raw
	}
	return p
}

func TestReconcileSaleTotalsRejectsInvalidLineAmongValidLines(t *testing.T) {
	svc, ctx, port := reconcileFixture(t, nil, nil)
	base := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, 0, 0, nil)
	for _, bad := range []types.ProcessSaleItem{
		{Quantity: 1},
		{ProductID: "prod-a", Quantity: 0},
		{ProductID: "prod-a", Quantity: math.NaN()},
	} {
		p := base
		p.Items = append(append([]types.ProcessSaleItem(nil), base.Items...), bad)
		if _, err := svc.reconcileSaleTotals(ctx, port, p); err == nil {
			t.Errorf("invalid line was silently omitted: %+v", bad)
		}
	}
}

func TestReconcileSaleTotalsRejectsOutOfRangeSubtotal(t *testing.T) {
	svc, ctx, port := reconcileFixture(t, nil, nil)
	for _, quantities := range [][]float64{{1e15}, {4e14, 6e14}} {
		lines := make([]reconcileLine, len(quantities))
		for i, quantity := range quantities {
			lines[i] = reconcileLine{product: "prod-a", qty: quantity}
		}
		p := reconcileParams(lines, 0, 0, nil)
		if _, err := svc.reconcileSaleTotals(ctx, port, p); err == nil || !strings.Contains(err.Error(), "supported range") {
			t.Errorf("quantities %v returned %v, want supported-range error", quantities, err)
		}
	}
}

func TestReconcileSaleTotalsRejectsOutOfRangeTotal(t *testing.T) {
	svc, ctx, port := reconcileFixture(t, []float64{100}, nil)
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 6e14}}, 0, 0, nil)
	if _, err := svc.reconcileSaleTotals(ctx, port, p); err == nil || !strings.Contains(err.Error(), "sale total exceeds the supported range") {
		t.Fatalf("sale returned %v, want total-range error", err)
	}
}

func TestReconcileSaleTotals_SnapshotsAuthoritativeProductIdentity(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, nil, func(mock *testutil.MockEntityRepository) {
		mock.Seed("Product", map[string]any{"id": "prod-a", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Juice", "sku": "JUICE-1", "unit_of_measure": "l", "price": 100.0})
	})
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, 0, 0, nil)
	p.Items[0].ProductName, p.Items[0].SKU, p.Items[0].VariantName = "Forged name", "FORGED", "Forged variant"
	p.Items[0].UnitOfMeasure = "forged"
	got, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	if item := got.Items[0]; item.ProductName != "Juice" || item.SKU != "JUICE-1" || item.UnitOfMeasure != "l" || item.VariantName != "" {
		t.Fatalf("untrusted product identity persisted: %+v", item)
	}
}

// Items 97/98: tax is recomputed per line by the tax engine from the
// product's tax settings; prices are tax-exclusive.
func TestReconcileSaleTotals_Tax(t *testing.T) {
	tests := []struct {
		name     string
		rates    []float64
		lines    []reconcileLine
		discount float64
		tax      float64
		wantErr  bool
	}{
		// A rate-less product is taxed by every general rule of the
		// company's default zone (14% + 5% here).
		{name: "two rules: zero tax on a rate-less product is rejected", rates: []float64{14, 5}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 0, wantErr: true},
		{name: "single rate: zero tax on a rate-less product is rejected", rates: []float64{10}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 0, wantErr: true},
		{name: "known product rate: zero tax rejected", rates: []float64{10}, lines: []reconcileLine{{product: "prod-5", qty: 1}}, tax: 0, wantErr: true},
		{name: "known product rate plus rate-less line", rates: []float64{10}, lines: []reconcileLine{{product: "prod-5", qty: 1}, {product: "prod-a", qty: 1}}, tax: 15},
		{name: "known product rate plus rate-less line taxed short", rates: []float64{10}, lines: []reconcileLine{{product: "prod-5", qty: 1}, {product: "prod-a", qty: 1}}, tax: 5, wantErr: true},
		{name: "two rules: both levied", rates: []float64{14, 5}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 19},
		{name: "two rules: one rule's tax alone rejected", rates: []float64{14, 5}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 14, wantErr: true},
		{name: "two rules: above both rejected", rates: []float64{14, 5}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 20, wantErr: true},
		{name: "single rate: zero-rated product excluded from base", rates: []float64{10}, lines: []reconcileLine{{product: "prod-a", qty: 1}, {product: "prod-zero", qty: 1}}, tax: 10},
		{name: "single rate: whole-basket tax rejected", rates: []float64{10}, lines: []reconcileLine{{product: "prod-a", qty: 1}, {product: "prod-zero", qty: 1}}, tax: 15, wantErr: true},
		{name: "product rate wins over company rate", rates: []float64{10}, lines: []reconcileLine{{product: "prod-5", qty: 1}}, tax: 5},
		{name: "tax on the discounted net", rates: []float64{10}, lines: []reconcileLine{{product: "prod-a", qty: 1}}, discount: 20, tax: 8},
		{name: "nothing configured: no tax", lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 0},
		{name: "nothing configured: tax rejected", lines: []reconcileLine{{product: "prod-a", qty: 1}}, tax: 3, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, repo := reconcileFixture(t, tc.rates, nil)
			ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
			_, err := svc.reconcileSaleTotals(ctx, repo, reconcileParams(tc.lines, tc.discount, tc.tax, nil))
			if tc.wantErr && err == nil {
				t.Fatal("expected rejection")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// The booked tax and total are the server's: the client's tax figure is not
// compared, but its total must be the server's to the minor unit.
func TestReconcileSaleTotals_BooksServerTax(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, nil)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, 0, 9.99, nil)
	p.Total = decimal.NewFromInt(110)
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Tax.Equal(decimal.NewFromInt(10)) || !out.Total.Equal(decimal.NewFromInt(110)) || out.SaleItems[0].TaxTotal != 10 {
		t.Fatalf("booked tax %v total %v line tax %v, want the server's 10 / 110", out.Tax, out.Total, out.SaleItems[0].TaxTotal)
	}

	p = reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, 0, 10, nil)
	p.Total = decimal.NewFromFloat(109.99)
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("a total one cent short of the server's must be rejected")
	}
}

// Weighed quantities are priced per line in cents, and the lines add up to the
// booked subtotal.
func TestReconcileSaleTotals_LinesAddUpInCents(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, nil, nil)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 0.333}, {product: "prod-a", qty: 0.333}, {product: "prod-a", qty: 0.333}}, 0, 0, nil)
	p.Subtotal, p.Total = decimal.NewFromFloat(99.9), decimal.NewFromFloat(99.9)
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0.0
	for _, it := range out.SaleItems {
		sum += it.LineTotal
	}
	if math.Abs(sum-out.Subtotal.InexactFloat64()) > 1e-9 || !out.Subtotal.Equal(decimal.NewFromFloat(99.9)) {
		t.Fatalf("lines %v, subtotal %v", sum, out.Subtotal)
	}
}

// Item 99 / 219: persisted line discount, tax and total are server figures, and
// tax is attributed to a rule only when the rule is known.
func TestReconcileSaleTotals_ServerLineTotals(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, nil)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 2, discount: 20}, {product: "prod-zero", qty: 1}}, 45, 16.04, nil)
	p.Items[0].LineTotal = decimal.NewFromFloat(1) // client figures are ignored
	p.Items[0].TaxTotal = decimal.NewFromFloat(999)
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ unit, disc, tax, total float64 }{
		{100, 39.57, 16.04, 160.43},
		{50, 5.43, 0, 44.57},
	}
	for i, w := range want {
		got := out.SaleItems[i]
		if got.UnitPrice != w.unit || math.Abs(got.DiscountTotal-w.disc) > 1e-9 || math.Abs(got.TaxTotal-w.tax) > 1e-9 || math.Abs(got.LineTotal-w.total) > 1e-9 {
			t.Fatalf("line %d = %+v, want %+v", i, got, w)
		}
	}
	if taxes := out.Items[0].Taxes; len(taxes) != 1 || taxes[0].RuleID != "tr-a" || taxes[0].Amount != 16.04 || out.Items[0].TaxRate != 10 {
		t.Fatalf("line 0 attribution = %+v/%v", taxes, out.Items[0].TaxRate)
	}
	if len(out.Items[1].Taxes) != 0 {
		t.Fatalf("zero-rated line must not be attributed to a rule, got %+v", out.Items[1].Taxes)
	}
	if !out.Items[0].TaxTotal.Equal(decimal.NewFromFloat(16.04)) {
		t.Fatalf("items JSON tax = %v", out.Items[0].TaxTotal)
	}
	if !out.Items[0].UnitPrice.Equal(decimal.NewFromFloat(80.215)) {
		t.Fatalf("items JSON unit_price = %v, want net unit 80.215", out.Items[0].UnitPrice)
	}
}

// Item 223: verified promotional discount is not a manual discount; a claimed
// promotion the server does not grant fails the sale with 409.
func TestReconcileSaleTotals_PromotionVerification(t *testing.T) {
	seed := func(m *testutil.MockEntityRepository) {
		m.Seed("Promotion", map[string]any{
			"id": "promo-big", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Big",
			"status": "active", "promotion_type": "percentage", "applies_to": "all", "discount_value": 30.0,
		})
		m.Seed("Promotion", map[string]any{
			"id": "promo-vip", "tenant_id": "tenant-test", "company_id": "company-test", "name": "VIP",
			"status": "active", "promotion_type": "percentage", "applies_to": "all", "discount_value": 20.0,
			"requires_coupon_code": true, "coupon_code": "VIP",
		})
	}
	tests := []struct {
		name     string
		discount float64
		promos   []map[string]any
		wantCode int
		wantPaid float64
	}{
		{name: "verified promotion above the cashier cap", discount: 30, promos: []map[string]any{{"promotion_id": "promo-big", "discount": 30}}, wantPaid: 30},
		{name: "same discount without a promotion is over the cap", discount: 30, wantCode: 403},
		{name: "ungranted claim is rejected", discount: 5, promos: []map[string]any{{"promotion_id": "ghost"}}, wantCode: 409},
		{name: "extra manual discount within the cap", discount: 35, promos: []map[string]any{{"promotion_id": "promo-big"}}, wantPaid: 30},
		{name: "extra manual discount over the cap", discount: 45, promos: []map[string]any{{"promotion_id": "promo-big"}}, wantCode: 403},
		{name: "coupon-gated promotion without its code is rejected", discount: 20, promos: []map[string]any{{"promotion_id": "promo-vip"}}, wantCode: 409},
		{name: "granted and ungranted claims mixed", discount: 35, promos: []map[string]any{{"promotion_id": "promo-big"}, {"promotion_id": "ghost"}}, wantCode: 409},
		{name: "coupon-gated promotion with its code", discount: 20, promos: []map[string]any{{"promotion_id": "promo-vip", "coupon_code": "vip"}}, wantPaid: 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, repo := reconcileFixture(t, nil, seed)
			svc.auth = cappedAuthPort{maxDiscount: 10}
			out, err := svc.reconcileSaleTotals(ctx, repo, reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, tc.discount, 0, tc.promos))
			if tc.wantCode != 0 {
				if got := apperr.HTTPStatus(err); got != tc.wantCode {
					t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var verified []verifiedSalePromotion
			if err := json.Unmarshal(out.AppliedPromos, &verified); err != nil || len(verified) != 1 {
				t.Fatalf("verified payload %s (err %v)", out.AppliedPromos, err)
			}
			if verified[0].Discount != tc.wantPaid {
				t.Fatalf("verified discount = %v, want %v", verified[0].Discount, tc.wantPaid)
			}
		})
	}
}

// Reconciliation prices the lines; the inventory port owns the final stock
// decision and receives the sale's warehouse, variant, and merged quantity.
func TestSaleStockDelegatedToInventory(t *testing.T) {
	seed := func(m *testutil.MockEntityRepository) {
		m.Seed("Product", map[string]any{
			"id": "prod-t", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Tracked",
			"price": 10.0, "track_inventory": true,
		})
		m.Seed("Product", map[string]any{
			"id": "prod-v", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Shirt",
			"price": 10.0, "track_inventory": true,
		})
		m.Seed("ProductVariant", map[string]any{
			"id": "var-1", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "prod-v",
			"name": "Red", "price": 10.0,
		})
		m.Seed("ProductVariant", map[string]any{
			"id": "var-unbound", "tenant_id": "tenant-test", "company_id": "company-test",
			"name": "Unbound", "price": 10.0,
		})
	}
	tests := []struct {
		name, warehouse, lineWarehouse, product, variant string
		lines                                            []reconcileLine
		wantQty                                          float64
		wantStatus                                       int
	}{
		{name: "sale warehouse", warehouse: "wh-1", lines: []reconcileLine{{product: "prod-t", qty: 5}}, product: "prod-t", wantQty: 5},
		{name: "line warehouse overrides sale warehouse", warehouse: "wh-1", lineWarehouse: "wh-2", lines: []reconcileLine{{product: "prod-t", qty: 6}}, product: "prod-t", wantQty: 6},
		{name: "duplicate lines are merged", warehouse: "wh-1", lines: []reconcileLine{{product: "prod-t", qty: 3}, {product: "prod-t", qty: 3}}, product: "prod-t", wantQty: 6},
		{name: "variant is passed to inventory", warehouse: "wh-2", lines: []reconcileLine{{product: "prod-v", variant: "var-1", qty: 2}}, product: "prod-v", variant: "var-1", wantQty: 2},
		{name: "unbound variant cannot sell another product", warehouse: "wh-2", lines: []reconcileLine{{product: "prod-v", variant: "var-unbound", qty: 1}}, wantStatus: 422},
		{name: "product with variants requires one", warehouse: "wh-2", lines: []reconcileLine{{product: "prod-v", qty: 1}}, wantStatus: 422},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, repo := reconcileFixture(t, nil, seed)
			ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
			p := reconcileParams(tc.lines, 0, 0, nil)
			p.WarehouseID = tc.warehouse
			if tc.lineWarehouse != "" {
				p.Items[0].WarehouseID = tc.lineWarehouse
			}
			out, err := svc.reconcileSaleTotals(ctx, repo, p)
			if tc.wantStatus != 0 {
				if got := apperr.HTTPStatus(err); got != tc.wantStatus {
					t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantStatus)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			write := &recordingStockWrite{}
			svc.inventoryWrite = write
			out.InvoiceNumber = "S-000042"
			if err := svc.processSaleItems(ctx, repo, out); err != nil {
				t.Fatal(err)
			}
			if len(write.reqs) != 1 || len(write.reqs[0].Items) != 1 {
				t.Fatalf("stock updates = %+v, want one merged item", write.reqs)
			}
			item := write.reqs[0].Items[0]
			warehouse := tc.warehouse
			if tc.lineWarehouse != "" {
				warehouse = tc.lineWarehouse
			}
			if item.ProductID != tc.product || item.VariantID != tc.variant || item.WarehouseID != warehouse || item.Delta != -tc.wantQty || item.MovementType != "sale" || item.ReferenceID != p.SaleID {
				t.Fatalf("stock update = %+v, want %s/%s/%s quantity %v for sale %s", item, tc.product, tc.variant, warehouse, -tc.wantQty, p.SaleID)
			}
			if item.ReferenceNumber != "S-000042" {
				t.Fatalf("stock movement reference number = %q, want the sale number (the movement list is searched by it)", item.ReferenceNumber)
			}
		})
	}
}

// The POS taxes a variant line at the variant's own tax_rate when it has one.
func TestReconcileSaleTotals_VariantTaxRate(t *testing.T) {
	seed := func(m *testutil.MockEntityRepository) {
		m.Seed("ProductVariant", map[string]any{
			"id": "var-5", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "prod-a",
			"name": "Reduced", "price": 100.0, "tax_rate": 5.0,
		})
	}
	for _, tc := range []struct {
		tax     float64
		wantErr bool
	}{{tax: 5}, {tax: 0, wantErr: true}, {tax: 10, wantErr: true}} {
		svc, ctx, repo := reconcileFixture(t, []float64{10}, seed)
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
		_, err := svc.reconcileSaleTotals(ctx, repo, reconcileParams([]reconcileLine{{product: "prod-a", variant: "var-5", qty: 1}}, 0, tc.tax, nil))
		if (err != nil) != tc.wantErr {
			t.Fatalf("tax %.2f: err = %v, wantErr %v", tc.tax, err, tc.wantErr)
		}
	}
}

// S2-SAL-11: a manual discount above the cashier's cap needs a manager's
// approval token bound to the session and the discount; the POS gets the
// binding from the refusal's details.
func TestReconcileSaleTotals_DiscountApproval(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	issue := func(approver, session string, amount float64) string {
		tok, err := approval.Issue(approver, "tenant-test", "company-test", approval.Binding{
			Action: approval.ActionApplyDiscount, ResourceID: session, Amount: &amount,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	reused := issue("mgr-1", "sess-1", 30)
	tests := []struct {
		name       string
		token      string
		wantReason string
	}{
		{name: "no approval", wantReason: "approval_required"},
		{name: "manager approval", token: issue("mgr-1", "sess-1", 30)},
		{name: "approval for another session", token: issue("mgr-1", "sess-2", 30), wantReason: "approval_refused"},
		{name: "approval for a smaller discount", token: issue("mgr-1", "sess-1", 20), wantReason: "approval_refused"},
		{name: "self approval", token: issue("user-test", "sess-1", 30), wantReason: "approval_refused"},
		{name: "first use", token: reused},
		{name: "second use", token: reused, wantReason: "approval_refused"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, repo := reconcileFixture(t, nil, nil)
			svc.auth = cappedAuthPort{maxDiscount: 10}
			p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, 30, 0, nil)
			p.SessionID, p.DiscountApprovalToken = "sess-1", tc.token
			_, err := svc.reconcileSaleTotals(ctx, repo, p)
			if tc.wantReason == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ae *apperr.AppError
			if !errors.As(err, &ae) || apperr.HTTPStatus(err) != 403 {
				t.Fatalf("err = %v, want 403", err)
			}
			d, _ := ae.Details.(map[string]any)
			if d["reason"] != tc.wantReason || d["approval_action"] != approval.ActionApplyDiscount ||
				d["resource_id"] != "sess-1" || d["amount"] != 30.0 {
				t.Fatalf("details = %+v, want reason %s bound to sess-1 for 30", d, tc.wantReason)
			}
		})
	}
}

// A line below its product's minimum price needs a manager, even within the
// cashier's discount cap.
func TestReconcileSaleTotals_MinPriceFloor(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	seed := func(m *testutil.MockEntityRepository) {
		m.Seed("Product", map[string]any{"id": "prod-floor", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Floored", "price": 100.0, "min_price": 95.0})
	}
	run := func(t *testing.T, discount float64, token string) error {
		svc, ctx, repo := reconcileFixture(t, nil, seed)
		svc.auth = cappedAuthPort{maxDiscount: 10}
		p := reconcileParams([]reconcileLine{{product: "prod-a", qty: 1}}, discount, 0, nil)
		p.Items[0].ProductID = "prod-floor"
		p.SessionID, p.DiscountApprovalToken = "sess-1", token
		_, err := svc.reconcileSaleTotals(ctx, repo, p)
		return err
	}
	if err := run(t, 5, ""); err != nil {
		t.Fatalf("a discount down to the floor: %v", err)
	}
	err := run(t, 8, "")
	var ae *apperr.AppError
	if !errors.As(err, &ae) || apperr.HTTPStatus(err) != 403 {
		t.Fatalf("below the floor within the cap = %v, want 403", err)
	}
	if d, _ := ae.Details.(map[string]any); d["reason"] != "approval_required" || d["amount"] != 8.0 {
		t.Fatalf("details = %+v", ae.Details)
	}
	amount := 8.0
	tok, err := approval.Issue("mgr-1", "tenant-test", "company-test", approval.Binding{
		Action: approval.ActionApplyDiscount, ResourceID: "sess-1", Amount: &amount,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := run(t, 8, tok); err != nil {
		t.Fatalf("below the floor with a manager's approval: %v", err)
	}
}

func TestListCatalogRecordsByIDsBatchesBeyondRepositoryLimit(t *testing.T) {
	const count = 1001
	ids := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		ids[fmt.Sprintf("prod-%04d", i)] = struct{}{}
	}
	var calls int
	rows, err := listCatalogRecordsByIDs(context.Background(), "tenant", "company", ids,
		func(_ context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
			calls++
			batch := filters["id"].(map[string]any)["$in"].([]string)
			if limit != int32(len(batch)) || limit > catalogLookupBatchSize || offset != 0 ||
				filters["tenant_id"] != "tenant" || filters["company_id"] != "company" || filters["__skip_total"] != true {
				t.Fatalf("invalid catalog batch: limit=%d offset=%d filters=%v", limit, offset, filters)
			}
			page := make([]map[string]any, len(batch))
			for i, id := range batch {
				page[i] = map[string]any{"id": id}
			}
			return page, 0, nil
		})
	if err != nil || len(rows) != count || calls != 3 {
		t.Fatalf("loaded %d/%d catalog records in %d calls: %v", len(rows), count, calls, err)
	}
}
