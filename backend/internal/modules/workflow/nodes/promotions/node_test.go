package promotions

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakePromotions struct {
	plugincaps.SalesPromotionsPort
	matched map[string]any
	err     error
	got     map[string]any
}

func (f *fakePromotions) MatchCartPromotions(_ context.Context, input map[string]any) (map[string]any, error) {
	f.got = input
	return f.matched, f.err
}

func finalize(t *testing.T, ctx map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := FinalizeNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Inputs: map[string]any{"context": ctx}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	result, _ := res.Outputs["result"].(map[string]any)
	return result, res.Error
}

func discounts(list any) []float64 {
	var out []float64
	for _, entry := range list.([]any) {
		out = append(out, entry.(map[string]any)["discount"].(float64))
	}
	return out
}

func TestEvaluateCartNode(t *testing.T) {
	promos := &fakePromotions{matched: map[string]any{"total_discount": 5.0}}
	cart := map[string]any{"cart_total": 50.0, "channel": "pos"}
	res, err := EvaluateCartNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: nodes.Env{Promotions: promos}, Inputs: map[string]any{"input": cart},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("unexpected failure: %v %s", err, res.Error)
	}
	if !reflect.DeepEqual(promos.got, cart) || !reflect.DeepEqual(res.Outputs["context"], promos.matched) {
		t.Fatalf("the cart must reach the engine and its match must be the context: got %#v, out %#v", promos.got, res.Outputs)
	}

	promos.err = errors.New("promotion engine is down")
	if res, _ := (EvaluateCartNode{}).Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{Promotions: promos}, Inputs: map[string]any{"input": cart}}); res.Error != "promotion engine is down" {
		t.Fatalf("an engine error must fail the node, got %q", res.Error)
	}
	if res, _ := (EvaluateCartNode{}).Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{}, Inputs: map[string]any{"input": cart}}); res.Error != "promotion service is not configured" {
		t.Fatalf("a missing engine must fail the node, got %q", res.Error)
	}
}

func TestFinalizeKeepsADiscountWithinTheCaps(t *testing.T) {
	result, msg := finalize(t, map[string]any{
		"cart_total": 200.0, "total_discount": 30.0, "max_total_discount_pct": 25.0,
		"applied_promotions": []any{map[string]any{"promotion_id": "a", "discount": 20.0}, map[string]any{"promotion_id": "b", "discount": 10.0}},
	})
	if msg != "" {
		t.Fatalf("unexpected error: %s", msg)
	}
	if result["total_discount"] != 30.0 || result["final_total"] != 170.0 || result["discount_capped"] != false || result["requested_discount"] != 30.0 {
		t.Fatalf("a discount under the cap must stand, got %#v", result)
	}
	if got := discounts(result["applied_promotions"]); !reflect.DeepEqual(got, []float64{20, 10}) {
		t.Fatalf("uncapped promotions must be unchanged, got %v", got)
	}
}

// The cap used to reduce total_discount only, so the promotions kept adding up
// to the uncapped amount.
func TestFinalizeProratesPromotionsAndLinesToACappedTotal(t *testing.T) {
	cases := []struct {
		name        string
		ctx         map[string]any
		wantTotal   float64
		wantApplied []float64
		wantLines   []float64
	}{
		{
			name: "percentage cap",
			ctx: map[string]any{
				"cart_total": 100.0, "total_discount": 60.0, "max_total_discount_pct": 30.0,
				"applied_promotions": []any{map[string]any{"discount": 40.0}, map[string]any{"discount": 20.0}},
				"items":              []any{map[string]any{"product_id": "p1", "discount": 45.0}, map[string]any{"product_id": "p2", "discount": 15.0}, map[string]any{"product_id": "p3"}},
			},
			wantTotal: 30, wantApplied: []float64{20, 10}, wantLines: []float64{22.5, 7.5},
		},
		{
			name: "default cap of half the cart when the policy set none",
			ctx: map[string]any{
				"cart_total": 80.0, "total_discount": 70.0,
				"applied_promotions": []map[string]any{{"discount": 35.0}, {"discount": 35.0}},
			},
			wantTotal: 40, wantApplied: []float64{20, 20},
		},
		{
			name: "a discount can never exceed the cart",
			ctx: map[string]any{
				"cart_total": 50.0, "total_discount": 90.0, "max_total_discount_pct": 100.0,
				"applied_promotions": []any{map[string]any{"discount": 60.0}, map[string]any{"discount": 30.0}},
			},
			wantTotal: 50, wantApplied: []float64{33.33, 16.67},
		},
		{
			name: "three equal shares lose no cent",
			ctx: map[string]any{
				"cart_total": 100.0, "total_discount": 30.0, "max_total_discount_pct": 10.0,
				"applied_promotions": []any{map[string]any{"discount": 10.0}, map[string]any{"discount": 10.0}, map[string]any{"discount": 10.0}},
			},
			wantTotal: 10, wantApplied: []float64{3.34, 3.33, 3.33},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, msg := finalize(t, tc.ctx)
			if msg != "" {
				t.Fatalf("unexpected error: %s", msg)
			}
			if result["total_discount"] != tc.wantTotal || result["discount_capped"] != true {
				t.Fatalf("total_discount = %v capped = %v, want %v capped", result["total_discount"], result["discount_capped"], tc.wantTotal)
			}
			if result["final_total"] != tc.ctx["cart_total"].(float64)-tc.wantTotal {
				t.Fatalf("final_total = %v", result["final_total"])
			}
			if got := discounts(result["applied_promotions"]); !reflect.DeepEqual(got, tc.wantApplied) {
				t.Fatalf("promotion discounts = %v, want %v (they must add up to the capped total)", got, tc.wantApplied)
			}
			if tc.wantLines != nil {
				lines := result["items"].([]any)
				if got := discounts(lines[:2]); !reflect.DeepEqual(got, tc.wantLines) {
					t.Fatalf("line discounts = %v, want %v", got, tc.wantLines)
				}
				if _, has := lines[2].(map[string]any)["discount"]; has {
					t.Fatal("a line without a discount must stay without one")
				}
			}
		})
	}
}

func TestFinalizeDoesNotWriteIntoItsInput(t *testing.T) {
	promotions := []any{map[string]any{"promotion_id": "a", "discount": 80.0}}
	ctx := map[string]any{"cart_total": 100.0, "total_discount": 80.0, "auto_apply": false, "applied_promotions": promotions}
	before := map[string]any{"cart_total": 100.0, "total_discount": 80.0, "auto_apply": false, "applied_promotions": []any{map[string]any{"promotion_id": "a", "discount": 80.0}}}

	result, msg := finalize(t, ctx)
	if msg != "" {
		t.Fatalf("unexpected error: %s", msg)
	}
	if !reflect.DeepEqual(ctx, before) {
		t.Fatalf("the context is the upstream node's output and must not change, got %#v", ctx)
	}
	if result["total_discount"] != 0.0 || result["final_total"] != 100.0 || len(result["applied_promotions"].([]any)) != 0 || result["auto_apply"] != false {
		t.Fatalf("without auto-apply nothing is discounted, got %#v", result)
	}
}

func TestFinalizeRejectsInvalidAmounts(t *testing.T) {
	result, msg := finalize(t, map[string]any{"cart_total": 100.0, "total_discount": -15.0})
	if msg != "" || result["total_discount"] != 0.0 || result["final_total"] != 100.0 {
		t.Fatalf("a negative discount must count as none, got %q %#v", msg, result)
	}
	if _, msg := finalize(t, map[string]any{"cart_total": -1.0, "total_discount": 0.0}); !strings.Contains(msg, "cart_total cannot be negative") {
		t.Fatalf("a negative cart must fail, got %q", msg)
	}
	if _, msg := finalize(t, map[string]any{"cart_total": 10.0, "max_total_discount_pct": -5.0}); !strings.Contains(msg, "max_total_discount_pct") {
		t.Fatalf("a negative cap must fail instead of lifting the cap, got %q", msg)
	}
	result, msg = finalize(t, map[string]any{"cart_total": 10.0, "total_discount": 4.0, "max_total_discount_pct": 0.0})
	if msg != "" || result["total_discount"] != 0.0 || result["max_total_discount_pct"] != 0.0 {
		t.Fatalf("a cap of zero allows no discount, got %q %#v", msg, result)
	}
}
