package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

func line(product string, qty, unit float64) types.LineItemDTO {
	return types.LineItemDTO{
		ProductID: product, Quantity: qty,
		UnitPrice: decimal.NewFromFloat(unit), LineTotal: decimal.NewFromFloat(qty * unit),
	}
}

func TestComputePromoDiscount(t *testing.T) {
	items := []types.LineItemDTO{line("p1", 5, 10), line("p2", 2, 20)}
	d := decimal.NewFromFloat
	cases := []struct {
		name  string
		promo types.Promotion
		total float64
		want  float64
	}{
		{"percentage", types.Promotion{PromotionType: "percentage", DiscountValue: d(10)}, 90, 9},
		{"percentage capped by max_discount_amount", types.Promotion{PromotionType: "percentage", DiscountValue: d(50), MaxDiscountAmount: d(20)}, 90, 20},
		{"fixed amount", types.Promotion{PromotionType: "fixed_amount", DiscountValue: d(15)}, 90, 15},
		{"fixed amount never above the lines", types.Promotion{PromotionType: "fixed_amount", DiscountValue: d(500)}, 90, 90},
		{"unknown type grants nothing", types.Promotion{PromotionType: "percentage_discount", DiscountValue: d(10)}, 90, 0},
		{"buy 2 get 1: one free p1 (5 units), none of p2", types.Promotion{PromotionType: "buy_x_get_y", BuyQuantity: 2, GetQuantity: 1}, 90, 10},
		{"buy 1 get 1", types.Promotion{PromotionType: "buy_x_get_y", BuyQuantity: 1, GetQuantity: 1}, 90, 2*10 + 1*20},
		{"buy x get y without quantities grants nothing", types.Promotion{PromotionType: "buy_x_get_y"}, 90, 0},
		{"tiered picks the highest reached tier", types.Promotion{PromotionType: "tiered_discount", Tiers: []types.PromotionTier{
			{MinAmount: d(50), Percentage: d(5)}, {MinAmount: d(80), Percentage: d(10)}, {MinAmount: d(200), Percentage: d(20)},
		}}, 90, 9},
		{"legacy duplicate threshold picks highest discount", types.Promotion{PromotionType: "tiered_discount", Tiers: []types.PromotionTier{
			{MinAmount: d(50), Percentage: d(5)}, {MinAmount: d(50), Percentage: d(10)},
		}}, 90, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := computePromoDiscount(tc.promo, tc.total, items); got != tc.want {
				t.Fatalf("discount = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsPromoValid(t *testing.T) {
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	day := func(s string) *time.Time { v, _ := time.Parse("2006-01-02", s); return &v }
	cases := []struct {
		name  string
		promo types.Promotion
		total float64
		want  bool
	}{
		{"open window", types.Promotion{}, 10, true},
		{"not started", types.Promotion{StartsAt: day("2026-10-16")}, 10, false},
		{"last day is inclusive", types.Promotion{EndsAt: day("2026-10-15")}, 10, true},
		{"ended", types.Promotion{EndsAt: day("2026-10-14")}, 10, false},
		{"below min order", types.Promotion{MinOrderAmount: decimal.NewFromInt(50)}, 10, false},
		{"at min order", types.Promotion{MinOrderAmount: decimal.NewFromInt(50)}, 50, true},
	}
	for _, tc := range cases {
		if got := isPromoValid(tc.promo, now, tc.total, time.UTC); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPromotionEligibleLines(t *testing.T) {
	items := []types.LineItemDTO{line("p1", 1, 10), line("p2", 1, 20), line("p3", 1, 0)}
	categories := map[string][]string{"p1": {"cat-a"}, "p2": {"cat-b", "cat-c"}}
	cases := []struct {
		name  string
		promo types.Promotion
		want  []string
	}{
		{"all lines except zero-priced", types.Promotion{AppliesTo: "all"}, []string{"p1", "p2"}},
		{"selected products", types.Promotion{AppliesTo: "products", ProductIDs: []string{"p2", "p9"}}, []string{"p2"}},
		{"selected categories", types.Promotion{AppliesTo: "categories", CategoryIDs: []string{"cat-c"}}, []string{"p2"}},
		{"no matching category", types.Promotion{AppliesTo: "categories", CategoryIDs: []string{"cat-z"}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := promotionEligibleLines(tc.promo, items, categories)
			if len(got) != len(tc.want) {
				t.Fatalf("eligible = %v, want %v", got, tc.want)
			}
			for i, id := range tc.want {
				if got[i].ProductID != id {
					t.Fatalf("eligible[%d] = %s, want %s", i, got[i].ProductID, id)
				}
			}
		})
	}
}

func TestApplyPromotionStacking(t *testing.T) {
	match := func(id string, amount float64) types.PromotionMatch {
		return types.PromotionMatch{PromotionID: id, Discount: decimal.NewFromFloat(amount)}
	}
	applied := []types.PromotionMatch{match("a", 5), match("b", 8)}

	rejected := map[string]string{}
	got, _ := applyPromotionStacking(context.Background(), 100, applied, map[string]bool{"a": true, "b": true}, rejected)
	if len(got) != 2 || len(rejected) != 0 {
		t.Fatalf("stackable promotions must combine: %v %v", got, rejected)
	}

	rejected = map[string]string{}
	got, _ = applyPromotionStacking(context.Background(), 100, applied, map[string]bool{"a": true, "b": false}, rejected)
	if len(got) != 1 || got[0].PromotionID != "b" || rejected["a"] == "" {
		t.Fatalf("a non-stackable promotion keeps only the best: %v %v", got, rejected)
	}

	rejected = map[string]string{}
	got, _ = applyPromotionStacking(context.Background(), 100, applied[:1], map[string]bool{}, rejected)
	if len(got) != 1 || len(rejected) != 0 {
		t.Fatalf("a single promotion always applies: %v %v", got, rejected)
	}
}

func TestPromotionRecordFromRow(t *testing.T) {
	rec, err := promotionRecordFromRow(map[string]any{
		"id": "p1", "company_id": "c1", "status": "active", "promotion_type": "buy_x_get_y",
		"buy_quantity": 1.0, "get_quantity": 1.0, "applies_to": "products", "product_ids": []any{"x"},
		"tiers": []any{}, "starts_at": "2026-10-01T00:00:00+00:00", "archived": false,
	})
	if err != nil || !rec.Usable || rec.BuyQuantity != 1 || rec.ProductIDs[0] != "x" || rec.StartsAt == nil {
		t.Fatalf("unexpected record %+v (%v)", rec, err)
	}
	for _, row := range []map[string]any{
		{"id": "p2", "status": "paused"},
		{"id": "p3", "status": "active", "archived": true},
		{"id": "p4", "status": "draft"},
	} {
		if rec, _ := promotionRecordFromRow(row); rec.Usable {
			t.Fatalf("%v must not be usable", row)
		}
	}
}
