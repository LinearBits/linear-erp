package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type testPromotionsLookup struct {
	repo plugincaps.CRUDPort
}

func (p testPromotionsLookup) ListPromotions(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.List(ctx, "Promotion", filters, limit, offset)
}

// A promotion for a segment is for its members only, and segments are read only
// when a promotion asks for them.
func TestPromotionEngine_ApplyPromotions_CustomerSegment(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = tenantStatusFilter
	repo.Seed("Promotion", map[string]any{
		"id": "promo-vip", "tenant_id": "t1", "company_id": "c1", "status": "active", "applies_to": "all",
		"promotion_type": "fixed_amount", "discount_value": 5.0, "customer_segment_ids": []any{"vip", "lapsed"},
	})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "price": 50.0})
	e := newTestPromotionEngine(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	applied := func(customerID string) int {
		t.Helper()
		out, err := e.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
			TenantID: "t1", CustomerID: customerID,
			Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromFloat(50.0)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return len(out.AppliedPromotions)
	}
	if applied("member") != 0 {
		t.Fatal("without segments the promotion is for nobody")
	}
	asked := 0
	e.segments = func(_ context.Context, customerID string) ([]string, error) {
		asked++
		return map[string][]string{"member": {"new", "lapsed"}, "other": {"new"}}[customerID], nil
	}
	if applied("member") != 1 || applied("other") != 0 || applied("") != 0 || asked != 2 {
		t.Fatalf("a member gets it and nobody else does; segments were read %d times", asked)
	}
}

type recordingPromotionsLookup struct {
	promotionCalls int
	tenantID       string
	companyID      string
}

func (p *recordingPromotionsLookup) ListPromotions(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	p.promotionCalls++
	p.tenantID, _ = filters["tenant_id"].(string)
	p.companyID, _ = filters["company_id"].(string)
	return []map[string]any{{
		"id": "promo-owner-port", "company_id": "company-owner", "status": "active", "name": "Owner Port",
		"promotion_type": "fixed_amount", "discount_value": 5.0, "applies_to": "all",
	}}, 1, nil
}

func newTestPromotionEngine(repo *testutil.MockEntityRepository) *PromotionEngine {
	crudPort := crud.NewCRUDPort(repo)
	return NewPromotionEngine(crudPort, testPromotionsLookup{repo: crudPort}, plugincaps.NewCRUDCustomerLookup(crudPort))
}

func TestPromotionPreviewAndCheckoutShareTheCappedBreakdown(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "JPY"})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "price": 21.0})
	for _, p := range []struct {
		id       string
		priority int
	}{
		{"low", 1},
		{"high", 2},
	} {
		repo.Seed("Promotion", map[string]any{
			"id": p.id, "tenant_id": "t1", "company_id": "c1", "status": "active",
			"promotion_type": "fixed_amount", "applies_to": "all", "discount_value": 8, "stackable": true, "priority": p.priority,
		})
	}
	engine := newTestPromotionEngine(repo)
	preview, err := engine.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
		Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !preview.TotalDiscount.Equal(decimal.NewFromInt(10)) || !preview.FinalTotal.Equal(decimal.NewFromInt(11)) ||
		len(preview.AppliedPromotions) != 2 || preview.AppliedPromotions[0].PromotionID != "high" ||
		!preview.AppliedPromotions[0].Discount.Equal(decimal.NewFromInt(8)) ||
		!preview.AppliedPromotions[1].Discount.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("preview = %+v", preview)
	}
	svc := &DefaultService{promos: engine}
	total, raw, _, err := svc.verifySaleAppliedPromotions(ctx, crud.NewCRUDPort(repo), saleParams{
		TenantID: "t1", CompanyID: "c1", Currency: "JPY",
		AppliedPromos: []byte(`[{"promotion_id":"low"},{"promotion_id":"high"}]`),
	}, []types.SaleItem{{ProductID: "p1", UnitPrice: 21, Quantity: 1}})
	if err != nil || total != 10 {
		t.Fatalf("checkout discount = %v, %v", total, err)
	}
	var recorded []verifiedSalePromotion
	if err := json.Unmarshal(raw, &recorded); err != nil || len(recorded) != 2 || recorded[0].Discount != 2 || recorded[1].Discount != 8 {
		t.Fatalf("checkout breakdown = %s, %v", raw, err)
	}
}

func TestPromotionsLeaveGiftCardValueUndiscounted(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "shoes", "tenant_id": "t1", "company_id": "c1", "price": 50.0})
	repo.Seed("Product", map[string]any{"id": "card", "tenant_id": "t1", "company_id": "c1", "price": 200.0, "product_type": "gift_card"})
	repo.Seed("Promotion", map[string]any{
		"id": "twenty", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"promotion_type": "percentage", "applies_to": "all", "discount_value": 20,
	})
	repo.Seed("Promotion", map[string]any{
		"id": "big-basket", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"promotion_type": "fixed_amount", "applies_to": "all", "discount_value": 30, "min_order_amount": 100,
	})
	engine := newTestPromotionEngine(repo)
	svc := &DefaultService{promos: engine}
	cart := []types.SaleItem{{ProductID: "shoes", UnitPrice: 50, Quantity: 1}, {ProductID: "card", UnitPrice: 200, Quantity: 1}}
	verify := func(claim string) (float64, error) {
		total, _, _, err := svc.verifySaleAppliedPromotions(ctx, crud.NewCRUDPort(repo), saleParams{
			TenantID: "t1", CompanyID: "c1", Currency: "USD",
			AppliedPromos: []byte(`[{"promotion_id":"` + claim + `"}]`),
		}, cart)
		return total, err
	}
	if total, err := verify("twenty"); err != nil || total != 10 {
		t.Fatalf("20%% promotion = %v, %v; want 10 (20%% of the 50 of goods)", total, err)
	}
	if total, err := verify("big-basket"); err == nil {
		t.Fatalf("a 100 minimum met only with gift card value granted %v", total)
	}
	// The 50% cap on promotions is half the goods, not half the cart.
	repo.Seed("Promotion", map[string]any{
		"id": "all-off", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"promotion_type": "percentage", "applies_to": "all", "discount_value": 100,
	})
	if total, err := verify("all-off"); err != nil || total != 25 {
		t.Fatalf("100%% promotion = %v, %v; want 25 (the 50%% cap on 50 of goods)", total, err)
	}
}

// The preview prices each line as checkout will (the customer's price list,
// not the catalog price), so a minimum the catalog price meets but the
// customer's price does not is not granted.
func TestPromotionPreviewPricesLinesForTheCustomer(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "price": 100.0})
	repo.Seed("Promotion", map[string]any{
		"id": "ninety", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"promotion_type": "percentage", "applies_to": "all", "discount_value": 10, "min_order_amount": 90,
	})
	engine := newTestPromotionEngine(repo)
	engine.linePrice = func(_ context.Context, req types.ResolvePriceRequest) (float64, error) {
		if req.CustomerID == "wholesale" || req.Channel != "pos" {
			return 80, nil
		}
		return 100, nil
	}
	channel := "pos"
	preview := func(customer string) *types.ApplyPromotionsResponse {
		out, err := engine.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
			CustomerID: customer, Channel: channel,
			Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromInt(100)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := preview("walk-in"); len(got.AppliedPromotions) != 1 || !got.TotalDiscount.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("walk-in preview = %+v, want 10 off 100", got)
	}
	if got := preview("wholesale"); len(got.AppliedPromotions) != 0 || !got.CartTotal.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("wholesale preview = %+v, want no promotion on an 80 cart", got)
	}
	// An order from the online page is paid at the till's prices.
	channel = "web"
	if got := preview("walk-in"); len(got.AppliedPromotions) != 1 || !got.CartTotal.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("online preview = %+v, want 10 off 100", got)
	}
}

func TestPromotionPreviewChecksPerCustomerClaims(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "price": 20.0})
	repo.Seed("Promotion", map[string]any{
		"id": "once", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"promotion_type": "fixed_amount", "applies_to": "all", "discount_value": 5, "max_uses_per_customer": 1,
	})
	repo.Seed(salePromotionClaimEntity, map[string]any{
		"id": "claim", "tenant_id": "t1", "company_id": "c1", "promotion_id": "once", "customer_id": "already-used", "released": false,
	})
	engine := newTestPromotionEngine(repo)
	for customer, want := range map[string]int{"": 0, "already-used": 0, "eligible": 1} {
		out, err := engine.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
			CustomerID: customer, Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil || len(out.AppliedPromotions) != want {
			t.Fatalf("customer %q: %+v, %v", customer, out, err)
		}
	}
}

func TestPromotionCapUsesTheCartMinorUnitsBeforeMultiplying(t *testing.T) {
	low, high := 0.1, 0.7
	matched := PromotionMatchResult{
		CartTotal: low + high, GoodsTotal: low + high,
		Applied: []types.PromotionMatch{{
			PromotionID: "offer", Discount: decimal.RequireFromString("0.50"),
		}},
	}
	_, total := capPromotionDiscounts(matched, promotionsApplyPolicy{AutoApply: true, MaxTotalDiscountPct: 50}, 2)
	if !total.Equal(decimal.RequireFromString("0.40")) {
		t.Fatalf("50%% discount cap for an $0.80 cart = %s", total)
	}
}

func TestPromotionEngine_ReadsPromotionsThroughOwnerCapability(t *testing.T) {
	lookup := &recordingPromotionsLookup{}
	engine := NewPromotionEngine(nil, lookup, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-owner", CompanyID: "company-owner"})

	out, err := engine.MatchPromotionsForApply(ctx, types.ApplyPromotionsRequest{
		TenantID: "tenant-owner",
		Items:    []types.LineItemDTO{{ProductID: "product-1", Quantity: 1, UnitPrice: decimal.NewFromFloat(20)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if lookup.promotionCalls != 1 || lookup.tenantID != "tenant-owner" || lookup.companyID != "company-owner" || len(out.Applied) != 1 {
		t.Fatalf("owner capability calls=%d tenant=%q company=%q applied=%v", lookup.promotionCalls, lookup.tenantID, lookup.companyID, out.Applied)
	}
}

type offPromotionsLookup struct{}

func (offPromotionsLookup) ListPromotions(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, fmt.Errorf("capability %q: %w", plugincaps.CapPromotionsLookup, plugincaps.ErrCapabilityUnavailable)
}

// With the promotions app off the till prices a cart with no promotion,
// instead of failing it.
func TestPromotionEngine_AppliesNothingWhenPromotionsAreOff(t *testing.T) {
	engine := NewPromotionEngine(nil, offPromotionsLookup{}, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	out, err := engine.MatchPromotionsForApply(ctx, types.ApplyPromotionsRequest{
		TenantID: "t1",
		Items:    []types.LineItemDTO{{ProductID: "product-1", Quantity: 1, UnitPrice: decimal.NewFromFloat(20)}},
	})
	if err != nil {
		t.Fatalf("err = %v, want no promotions", err)
	}
	if len(out.Applied) != 0 || out.TotalDiscount != 0 {
		t.Fatalf("applied = %v, discount = %v; want none", out.Applied, out.TotalDiscount)
	}
}

type cappedCatalogPort struct {
	plugincaps.CRUDPort
	calls int
}

func (p *cappedCatalogPort) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	p.calls++
	if limit > 1000 {
		limit = 1000
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestListScopedByIDsAcrossRepositoryPageLimit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ids := make([]string, 0, 1004)
	for i := range 1001 {
		id := fmt.Sprintf("product-%04d", i)
		ids = append(ids, id)
		repo.Seed("Product", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "name": id, "price": 1.0,
		})
	}
	ids = append(ids, ids[0], ids[500], "foreign")
	repo.Seed("Product", map[string]any{
		"id": "foreign", "tenant_id": "t1", "company_id": "c2", "name": "Foreign", "price": 1.0,
	})
	port := &cappedCatalogPort{CRUDPort: crud.NewCRUDPort(repo)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	products, err := listScopedByIDs[types.Product](ctx, port, "Product", "t1", "c1", ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 1001 || port.calls != 3 || products[ids[1000]] == nil || products["foreign"] != nil {
		t.Fatalf("loaded %d scoped products in %d calls; final product present: %t; foreign product present: %t", len(products), port.calls, products[ids[1000]] != nil, products["foreign"] != nil)
	}
}

func tenantStatusFilter(entity string, filters map[string]any, items []map[string]any) []map[string]any {
	if entity != "Promotion" && entity != "LoyaltyProgram" && entity != "LoyaltyAccount" && entity != "Coupon" {
		return items
	}
	var out []map[string]any
	for _, it := range items {
		if filters["tenant_id"] != nil && crud.Stringify(it["tenant_id"]) != crud.Stringify(filters["tenant_id"]) {
			continue
		}
		if filters["status"] != nil && crud.Stringify(it["status"]) != crud.Stringify(filters["status"]) {
			continue
		}
		if filters["code"] != nil && crud.Stringify(it["code"]) != crud.Stringify(filters["code"]) {
			continue
		}
		if filters["customer_id"] != nil &&
			crud.Stringify(it["customer_id"]) != crud.Stringify(filters["customer_id"]) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func seedPromoProducts(repo *testutil.MockEntityRepository) {
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "price": 10.0})
	repo.Seed("Product", map[string]any{"id": "p100", "tenant_id": "t1", "company_id": "c1", "name": "P100", "price": 100.0})
	repo.Seed("Product", map[string]any{"id": "p50", "tenant_id": "t1", "company_id": "c1", "name": "P50", "price": 50.0, "category_id": "cat-50"})
}

func TestPromotionEngine_MatchPromotions_Table(t *testing.T) {
	line := func(pid string, qty, unit float64) types.LineItemDTO {
		return types.LineItemDTO{ProductID: pid, Quantity: qty, UnitPrice: decimal.NewFromFloat(unit)}
	}
	today := time.Now().UTC().Format("2006-01-02")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	tests := []struct {
		name     string
		promos   []map[string]any
		items    []types.LineItemDTO
		coupons  []string
		want     float64
		wantIDs  []string
		wantCode int
	}{
		{
			name:   "percentage",
			promos: []map[string]any{{"id": "pct", "promotion_type": "percentage", "discount_value": 10.0}},
			items:  []types.LineItemDTO{line("p100", 1, 100)}, want: 10, wantIDs: []string{"pct"},
		},
		{
			name:   "below min order",
			promos: []map[string]any{{"id": "min", "promotion_type": "fixed_amount", "discount_value": 5.0, "min_order_amount": 500.0}},
			items:  []types.LineItemDTO{line("p50", 1, 50)}, want: 0,
		},
		{
			name:   "buy one get one",
			promos: []map[string]any{{"id": "bogo", "promotion_type": "buy_x_get_y", "buy_quantity": 1, "get_quantity": 1}},
			items:  []types.LineItemDTO{line("p1", 3, 10)}, want: 10, wantIDs: []string{"bogo"},
		},
		{
			name:   "buy x get y",
			promos: []map[string]any{{"id": "bxgy", "promotion_type": "buy_x_get_y", "buy_quantity": 2, "get_quantity": 1}},
			items:  []types.LineItemDTO{line("p1", 5, 10)}, want: 10, wantIDs: []string{"bxgy"},
		},
		{
			name: "tiered",
			promos: []map[string]any{{"id": "tier", "promotion_type": "tiered_discount", "tiers": []any{
				map[string]any{"min_amount": 100.0, "percentage": 10.0},
				map[string]any{"min_amount": 200.0, "percentage": 20.0},
			}}},
			items: []types.LineItemDTO{line("p50", 3, 50)}, want: 15, wantIDs: []string{"tier"},
		},
		{
			name:   "max_discount_amount caps the discount",
			promos: []map[string]any{{"id": "cols", "promotion_type": "percentage", "discount_value": 50.0, "max_discount_amount": 20.0, "min_order_amount": 10.0}},
			items:  []types.LineItemDTO{line("p100", 1, 100)}, want: 20, wantIDs: []string{"cols"},
		},
		{
			name:   "client unit price is ignored",
			promos: []map[string]any{{"id": "pct", "promotion_type": "percentage", "discount_value": 10.0}},
			items:  []types.LineItemDTO{line("p1", 1, 1000)}, want: 1, wantIDs: []string{"pct"},
		},
		{
			name:   "coupon-gated promotion without code",
			promos: []map[string]any{{"id": "vip", "promotion_type": "fixed_amount", "discount_value": 5.0, "requires_coupon_code": true, "coupon_code": "VIP"}},
			items:  []types.LineItemDTO{line("p100", 1, 100)}, want: 0,
		},
		{
			name:    "coupon-gated promotion with code (case-insensitive)",
			promos:  []map[string]any{{"id": "vip", "promotion_type": "fixed_amount", "discount_value": 5.0, "requires_coupon_code": true, "coupon_code": "VIP"}},
			items:   []types.LineItemDTO{line("p100", 1, 100)},
			coupons: []string{" vip "}, want: 5, wantIDs: []string{"vip"},
		},
		{
			name: "only the company's own promotions apply",
			promos: []map[string]any{
				{"id": "co2", "company_id": "c2", "promotion_type": "fixed_amount", "discount_value": 7.0},
				{"id": "wide", "company_id": "", "promotion_type": "fixed_amount", "discount_value": 3.0},
				{"id": "mine", "promotion_type": "fixed_amount", "discount_value": 2.0},
			},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 2, wantIDs: []string{"mine"},
		},
		{
			name: "paused, expired, draft and archived promotions do not apply",
			promos: []map[string]any{
				{"id": "paused", "status": "paused", "promotion_type": "fixed_amount", "discount_value": 1.0},
				{"id": "expired", "status": "expired", "promotion_type": "fixed_amount", "discount_value": 1.0},
				{"id": "arch", "archived": true, "promotion_type": "fixed_amount", "discount_value": 1.0},
				{"id": "draft", "status": "draft", "promotion_type": "fixed_amount", "discount_value": 1.0},
			},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 0,
		},
		{
			name: "applies_to products discounts only those lines",
			promos: []map[string]any{{"id": "target", "promotion_type": "percentage", "discount_value": 10.0,
				"applies_to": "products", "product_ids": []any{"p100"}}},
			items: []types.LineItemDTO{line("p100", 1, 100), line("p50", 2, 50)}, want: 10, wantIDs: []string{"target"},
		},
		{
			name: "applies_to categories discounts only lines in those categories",
			promos: []map[string]any{{"id": "cat", "promotion_type": "percentage", "discount_value": 10.0,
				"applies_to": "categories", "category_ids": []any{"cat-50"}}},
			items: []types.LineItemDTO{line("p100", 1, 100), line("p50", 2, 50)}, want: 10, wantIDs: []string{"cat"},
		},
		{
			name: "no line in the targeted category",
			promos: []map[string]any{{"id": "cat", "promotion_type": "percentage", "discount_value": 10.0,
				"applies_to": "categories", "category_ids": []any{"cat-none"}}},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 0,
		},
		{
			name: "stackable promotions combine",
			promos: []map[string]any{
				{"id": "a", "promotion_type": "fixed_amount", "discount_value": 5.0, "stackable": true},
				{"id": "b", "promotion_type": "fixed_amount", "discount_value": 3.0, "stackable": true},
			},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 8, wantIDs: []string{"a", "b"},
		},
		{
			name: "a non-stackable promotion keeps only the best",
			promos: []map[string]any{
				{"id": "a", "promotion_type": "fixed_amount", "discount_value": 5.0, "stackable": true},
				{"id": "b", "promotion_type": "fixed_amount", "discount_value": 7.0},
			},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 7, wantIDs: []string{"b"},
		},
		{
			// Whole-day rule: an end date of today is valid until the end of today.
			name: "end date of today still applies; yesterday's does not",
			promos: []map[string]any{
				{"id": "today", "promotion_type": "fixed_amount", "discount_value": 1.0, "stackable": true, "ends_at": today + "T00:00:00Z"},
				{"id": "yesterday", "promotion_type": "fixed_amount", "discount_value": 4.0, "stackable": true, "ends_at": yesterday + "T00:00:00Z"},
			},
			items: []types.LineItemDTO{line("p100", 1, 100)}, want: 1, wantIDs: []string{"today"},
		},
		{
			name:     "non-positive quantity is rejected",
			promos:   []map[string]any{{"id": "pct", "promotion_type": "percentage", "discount_value": 10.0}},
			items:    []types.LineItemDTO{line("p100", 0, 100)},
			wantCode: 422,
		},
		{
			name:     "unknown product is rejected",
			items:    []types.LineItemDTO{line("ghost", 1, 100)},
			wantCode: 422,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedPromoProducts(repo)
			for _, promo := range tc.promos {
				row := map[string]any{"tenant_id": "t1", "company_id": "c1", "name": promo["id"], "status": "active", "applies_to": "all"}
				for k, v := range promo {
					row[k] = v
				}
				repo.Seed("Promotion", row)
			}
			e := newTestPromotionEngine(repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			out, err := e.MatchPromotionsForApply(ctx, types.ApplyPromotionsRequest{Items: tc.items, Coupons: tc.coupons})
			if tc.wantCode != 0 {
				if got := apperr.HTTPStatus(err); got != tc.wantCode {
					t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(out.TotalDiscount-tc.want) > 0.001 {
				t.Fatalf("discount = %v, want %v (applied %+v, rejected %v)", out.TotalDiscount, tc.want, out.Applied, out.Rejected)
			}
			var ids []string
			for _, a := range out.Applied {
				ids = append(ids, a.PromotionID)
			}
			if strings.Join(ids, ",") != strings.Join(tc.wantIDs, ",") {
				t.Fatalf("applied = %v, want %v", ids, tc.wantIDs)
			}
		})
	}
}

func TestPromotionEngine_ApplyPromotions_CustomerGroup(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = tenantStatusFilter
	repo.Seed("Promotion", map[string]any{
		"id": "promo-cg", "tenant_id": "t1", "company_id": "c1", "status": "active", "applies_to": "all",
		"promotion_type": "fixed_amount", "discount_value": 5.0,
		"customer_group_ids": []any{"cg1"},
	})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "price": 50.0})
	repo.Seed("Customer", map[string]any{
		"id": "cust1", "tenant_id": "t1", "customer_group_id": "cg1",
	})
	repo.Seed("Customer", map[string]any{
		"id": "cust2", "tenant_id": "t1", "customer_group_id": "cg2",
	})

	e := newTestPromotionEngine(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	// Matching customer
	req1 := types.ApplyPromotionsRequest{
		TenantID: "t1", CustomerID: "cust1",
		Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromFloat(50.0)}},
	}
	out1, err := e.ApplyPromotions(ctx, req1)
	if err != nil {
		t.Fatal(err)
	}
	if len(out1.AppliedPromotions) == 0 {
		t.Fatalf("expected promotion to apply for cg1")
	}

	// Non-matching customer
	req2 := types.ApplyPromotionsRequest{
		TenantID: "t1", CustomerID: "cust2",
		Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromFloat(50.0)}},
	}
	out2, _ := e.ApplyPromotions(ctx, req2)
	if len(out2.AppliedPromotions) > 0 {
		t.Fatalf("expected no promotion to apply for cg2")
	}
}
