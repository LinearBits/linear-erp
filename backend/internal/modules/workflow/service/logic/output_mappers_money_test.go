package logic

import "testing"

// The mappers do not know the currency. Rounding their money to two decimals
// cut the third decimal of a three-decimal currency before the consumer, which
// rounds to the company's minor units, ever saw it: a 1.2345 KWD commission
// became 1.230 instead of 1.235 (commissions.fromLogic rounds 1.2345 to three).
func TestMoneyOutputsKeepTheDecimalsOfAnyCurrency(t *testing.T) {
	commission := mapCommissionsCalculateOutput(map[string]any{"commission_amount": 1.2345})
	if got := commission["commission_amount"]; got != 1.2345 {
		t.Fatalf("commission_amount = %v, want 1.2345 for the consumer to round", got)
	}
	// Float noise is still shed.
	noisy := mapCommissionsCalculateOutput(map[string]any{"commission_amount": 0.1 + 0.2})
	if got := noisy["commission_amount"]; got != 0.3 {
		t.Fatalf("commission_amount = %v, want 0.3", got)
	}

	credit := mapSalesCreditCheckOutput(
		map[string]any{"available_credit": 100.0, "order_total": 40.125},
		map[string]any{"approved": true},
	)
	if got := credit["limit_remaining"]; got != 59.875 {
		t.Fatalf("limit_remaining = %v, want 59.875", got)
	}
}

// Promotion money kept only two decimals: a 1.255 KWD discount became 1.26.
func TestPromotionOutputsKeepTheDecimalsOfAnyCurrency(t *testing.T) {
	out := mapPromotionsApplyOutput(map[string]any{"cart_total": 10.0}, map[string]any{"total_discount": 1.255})
	if got := out["total_discount"]; got != 1.255 {
		t.Fatalf("total_discount = %v, want 1.255", got)
	}
	if got := out["final_total"]; got != 8.745 {
		t.Fatalf("final_total = %v, want 8.745", got)
	}
}

// A rule that priced a line at zero (a free item) was charged the base
// price: zero counted as "no price". A price the rule sets is kept; only a
// missing or negative one falls back.
func TestPricingKeepsAZeroPriceTheRuleSet(t *testing.T) {
	input := map[string]any{"quantity": 2.0, "base_price": 15.0, "product_id": "p1"}
	free := mapPricingResolveOutput(input, map[string]any{"final_price": 0.0})
	if free["final_price"] != 0.0 || free["line_total"] != 0.0 {
		t.Fatalf("free line = %v, want price 0", free)
	}
	unset := mapPricingResolveOutput(input, map[string]any{})
	if unset["final_price"] != 15.0 || unset["line_total"] != 30.0 {
		t.Fatalf("unpriced line = %v, want the base price", unset)
	}
	unit := mapPricingResolveOutput(input, map[string]any{"unit_price": 12.5})
	if unit["final_price"] != 12.5 {
		t.Fatalf("unit_price line = %v, want 12.5", unit)
	}
	pair := mapPricingResolveOutput(input, map[string]any{"final_price": 12.5, "line_total": 20.0})
	if pair["final_price"] != 12.5 || pair["line_total"] != 20.0 {
		t.Fatalf("two for 20 = %v, want the total the rule set", pair)
	}
	negative := mapPricingResolveOutput(input, map[string]any{"final_price": -3.0})
	if negative["final_price"] != 15.0 {
		t.Fatalf("negative price = %v, want the base price", negative)
	}
}
