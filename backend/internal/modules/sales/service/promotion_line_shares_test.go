package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The server decides which lines carry a promotion: its own lines, split by
// their amounts (buy X get Y: by the units each line gets free). The preview
// says so per line, and checkout places the promotion on the same lines
// whatever line discounts the client sends.
func TestPromotionDiscountSitsOnItsOwnLines(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	for id, price := range map[string]float64{"shoes": 60, "socks": 10, "shirt": 40, "card": 50} {
		row := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "price": price}
		if id == "card" {
			row["product_type"] = "gift_card"
		}
		repo.Seed("Product", row)
	}
	repo.Seed("Promotion", map[string]any{
		"id": "feet", "tenant_id": "t1", "company_id": "c1", "status": "active", "stackable": true,
		"promotion_type": "percentage", "applies_to": "products", "product_ids": []any{"shoes", "socks"}, "discount_value": 10,
	})
	repo.Seed("Promotion", map[string]any{
		"id": "shirts", "tenant_id": "t1", "company_id": "c1", "status": "active", "stackable": true,
		"promotion_type": "buy_x_get_y", "applies_to": "products", "product_ids": []any{"shirt"}, "buy_quantity": 1, "get_quantity": 1,
	})
	engine := newTestPromotionEngine(repo)
	cart := []types.LineItemDTO{
		{ProductID: "card", Quantity: 1},
		{ProductID: "shoes", Quantity: 1},
		{ProductID: "shirt", Quantity: 2},
		{ProductID: "socks", Quantity: 1},
	}
	preview, err := engine.ApplyPromotions(ctx, types.ApplyPromotionsRequest{Items: cart})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[int]float64{"feet": {1: 6, 3: 1}, "shirts": {2: 40}}
	if len(preview.AppliedPromotions) != 2 {
		t.Fatalf("preview = %+v", preview.AppliedPromotions)
	}
	for _, m := range preview.AppliedPromotions {
		got := map[int]float64{}
		for _, l := range m.Lines {
			got[l.Index] = l.Discount.InexactFloat64()
		}
		if len(got) != len(want[m.PromotionID]) {
			t.Fatalf("%s lines = %v, want %v", m.PromotionID, got, want[m.PromotionID])
		}
		for i, v := range want[m.PromotionID] {
			if got[i] != v {
				t.Fatalf("%s lines = %v, want %v", m.PromotionID, got, want[m.PromotionID])
			}
		}
	}

	svc := &DefaultService{promos: engine}
	items := make([]types.SaleItem, len(cart))
	for i, l := range cart {
		price := map[string]float64{"shoes": 60, "socks": 10, "shirt": 40, "card": 50}[l.ProductID]
		items[i] = types.SaleItem{ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: price}
	}
	total, _, perLine, err := svc.verifySaleAppliedPromotions(ctx, crud.NewCRUDPort(repo), saleParams{
		TenantID: "t1", CompanyID: "c1", Currency: "USD",
		AppliedPromos: []byte(`[{"promotion_id":"feet"},{"promotion_id":"shirts"}]`),
	}, items)
	if err != nil || total != 47 {
		t.Fatalf("checkout promotions = %v, %v; want 47", total, err)
	}
	wantLines := []float64{0, 6, 40, 1}
	for i := range wantLines {
		if math.Abs(perLine[i]-wantLines[i]) > 1e-9 {
			t.Fatalf("per line = %v, want %v", perLine, wantLines)
		}
	}

	// Checkout books each promotion on those lines, not spread over the cart.
	gross := []float64{0, 60, 80, 10}
	got := allocateSaleLineDiscounts(gross, nil, perLine, 47, 2)
	if got[0] != 0 || got[1] != 6 || got[2] != 40 || got[3] != 1 {
		t.Fatalf("booked line discounts = %v, want [0 6 40 1]", got)
	}
	if !decimal.NewFromFloat(got[1] + got[2] + got[3]).Equal(decimal.NewFromInt(47)) {
		t.Fatalf("line discounts do not add up to the order discount: %v", got)
	}
}

// A promotion that ended before an offline till synced still counts for the
// sales it was rung up on, and for no later one.
func TestAPromotionIsJudgedWhenAQueuedSaleWasRungUp(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "shoes", "tenant_id": "t1", "company_id": "c1", "price": 60.0})
	repo.Seed("Promotion", map[string]any{
		"id": "feet", "tenant_id": "t1", "company_id": "c1", "status": "active", "promotion_type": "percentage",
		"applies_to": "all", "discount_value": 10, "ends_at": time.Now().AddDate(0, 0, -3).Format(time.RFC3339),
	})
	svc := &DefaultService{promos: newTestPromotionEngine(repo)}
	for daysAgo, want := range map[int]float64{5: 6, 1: 0} {
		at := time.Now().AddDate(0, 0, -daysAgo)
		total, _, _, err := svc.verifySaleAppliedPromotions(withSoldAt(ctx, &at), crud.NewCRUDPort(repo), saleParams{
			TenantID: "t1", CompanyID: "c1", Currency: "USD", AppliedPromos: []byte(`[{"promotion_id":"feet"}]`),
		}, []types.SaleItem{{ProductID: "shoes", Quantity: 1, UnitPrice: 60}})
		if total != want || (err == nil) != (want > 0) {
			t.Fatalf("%d days ago: discount %v, %v; want %v", daysAgo, total, err, want)
		}
	}
}
