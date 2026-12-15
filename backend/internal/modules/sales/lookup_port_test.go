package sales

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestApplyPromotionsRequestFromMap(t *testing.T) {
	t.Parallel()
	input := map[string]any{
		"customer_id": "cust-1",
		"channel":     "pos",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 10.5},
		},
	}
	req, err := applyPromotionsRequestFromMap(input)
	if err != nil {
		t.Fatal(err)
	}
	if req.CustomerID != "cust-1" || len(req.Items) != 1 || req.Items[0].Quantity != 2 {
		t.Fatalf("unexpected req: %+v", req)
	}
}

// A coupon-gated promotion matches only when the cart's coupon codes reach
// the engine.
func TestApplyPromotionsRequestFromMapReadsCoupons(t *testing.T) {
	t.Parallel()
	req, err := applyPromotionsRequestFromMap(map[string]any{
		"items":   []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
		"coupons": []any{" SAVE10 ", "", "VIP"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(req.Coupons, []string{"SAVE10", "VIP"}) {
		t.Fatalf("coupons = %#v, want the cart's codes", req.Coupons)
	}
}

// The sales policy call sends totals and no lines. The port must hand them to
// the policy table instead of failing with "items array is required", which
// made every company fall back to 50 % / auto-apply.
func TestMatchCartPromotionsPassesAnItemLessCartToThePolicy(t *testing.T) {
	t.Parallel()
	// No engine: a cart without lines must not reach it.
	out, err := promotionsPort{}.MatchCartPromotions(context.Background(), map[string]any{
		"cart_total": 180.5, "channel": "wholesale", "customer_group_id": "grp-1", "item_count": 3.0,
	})
	if err != nil {
		t.Fatalf("an item-less cart must not fail: %v", err)
	}
	if out["cart_total"] != 180.5 || out["item_count"] != 3.0 || out["channel"] != "wholesale" || out["customer_group_id"] != "grp-1" {
		t.Fatalf("the policy inputs must pass through, got %#v", out)
	}
	if out["total_discount"] != 0.0 || len(out["applied_promotions"].([]map[string]any)) != 0 {
		t.Fatalf("nothing can match a cart without lines, got %#v", out)
	}
}

func TestToAdapterFloat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   any
		want float64
	}{
		{nil, 0},
		{float64(1.5), 1.5},
		{int(3), 3},
		{json.Number("4.25"), 4.25},
		{"nope", 0},
	}
	for _, tc := range tests {
		if got := toAdapterFloat(tc.in); got != tc.want {
			t.Fatalf("toAdapterFloat(%v) = %v want %v", tc.in, got, tc.want)
		}
	}
}

func TestPromotionContextFromMatch(t *testing.T) {
	t.Parallel()
	m := service.PromotionMatchResult{
		CartTotal:     100,
		TotalDiscount: 10,
		Channel:       "pos",
		Applied: []types.PromotionMatch{
			{PromotionID: "p1", PromotionName: "Ten Off", Discount: decimal.NewFromInt(10)},
		},
		Items: []types.LineItemDTO{{ProductID: "prod-1", LineTotal: decimal.NewFromInt(100)}},
	}
	out := promotionContextFromMatch(m)
	if out["total_discount"] != 10.0 || out["cart_total"] != 100.0 {
		t.Fatalf("unexpected context: %+v", out)
	}
	applied, ok := out["applied_promotions"].([]map[string]any)
	if !ok || len(applied) != 1 {
		t.Fatalf("applied promotions: %+v", out["applied_promotions"])
	}
}

// A three-decimal currency's discount keeps its last minor unit on the way to
// the promotion policy.
func TestPromotionContextFromMatch_KeepsThreeDecimalAmounts(t *testing.T) {
	out := promotionContextFromMatch(service.PromotionMatchResult{TotalDiscount: 1.235, CartTotal: 12.345 + 0.1 + 0.2})
	if out["total_discount"] != 1.235 {
		t.Fatalf("total_discount = %v, want 1.235", out["total_discount"])
	}
	if out["cart_total"] != 12.645 {
		t.Fatalf("cart_total = %v, want 12.645", out["cart_total"])
	}
}

type offPromotions struct {
	plugincaps.PromotionsLookupPort
}

func (offPromotions) ListPromotions(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, plugincaps.ErrCapabilityUnavailable
}

// A till opening for a company with the promotions app off lists none, quietly.
func TestListPromotionsIsEmptyWhenTheAppIsOff(t *testing.T) {
	t.Parallel()
	items, err := promotionsPort{promotions: offPromotions{}}.ListPromotions(context.Background(), 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %v, err = %v; want none and no error", items, err)
	}
}
