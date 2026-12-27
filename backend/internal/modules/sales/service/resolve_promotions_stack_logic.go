package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const promotionsStackPolicyLogicKey = "promotions.stack_policy"

// What the promotions of a cart say themselves about being combined: one that
// is not marked for it makes the whole cart not combinable.
const (
	promotionsCombinable    = "combinable"
	promotionsNotCombinable = "not_combinable"
)

type promotionStackPolicyResult struct {
	Allowed         bool
	RejectionReason string
	// Own marks the answer of a rule the company wrote.
	Own bool
}

func evaluatePromotionStackPolicy(
	ctx context.Context,
	cartTotal float64,
	applied []types.PromotionMatch,
	combination string,
) promotionStackPolicyResult {
	if len(applied) <= 1 {
		return promotionStackPolicyResult{Allowed: true}
	}

	totalDiscount := 0.0
	for _, p := range applied {
		totalDiscount += p.Discount.InexactFloat64()
	}
	totalDiscountPct := 0.0
	if cartTotal > 0 {
		totalDiscountPct = (totalDiscount / cartTotal) * 100
	}

	input := map[string]any{
		"promo_count":        float64(len(applied)),
		"has_exclusive":      promotionStackHasExclusive(applied),
		"total_discount_pct": totalDiscountPct,
		"combination":        combination,
	}
	allowed := combination == promotionsCombinable

	r := logicinvoke.Resolve(ctx, promotionsStackPolicyLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return promotionStackPolicyResult{Allowed: allowed}
	}
	if r.Error != "" || len(r.Output) == 0 {
		// Logic engine was configured but errored — deny exclusive promotion stacking
		// to prevent unauthorized discount combinations.
		if promotionStackHasExclusive(applied) {
			return promotionStackPolicyResult{Allowed: false, RejectionReason: "exclusive promotion validation unavailable"}
		}
		return promotionStackPolicyResult{Allowed: allowed}
	}

	if v, ok := r.Output["allowed"].(bool); ok {
		allowed = v
	}
	return promotionStackPolicyResult{
		Allowed:         allowed,
		RejectionReason: trimLogicString(r.Output["rejection_reason"]),
		Own:             r.Source.Own(),
	}
}

func promotionStackHasExclusive(applied []types.PromotionMatch) bool {
	for _, p := range applied {
		if p.Type == "buy_x_get_y" {
			return true
		}
	}
	return false
}

func keepHighestPromotion(applied []types.PromotionMatch) []types.PromotionMatch {
	if len(applied) == 0 {
		return applied
	}
	best := applied[0]
	for _, p := range applied[1:] {
		if p.Discount.GreaterThan(best.Discount) {
			best = p
		}
	}
	return []types.PromotionMatch{best}
}

func trimLogicString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.Trim(s, `"`)
	}
	return strings.Trim(fmt.Sprint(v), `"`)
}
