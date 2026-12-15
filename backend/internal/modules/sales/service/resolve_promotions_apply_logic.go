package service

import (
	"context"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const promotionsApplyLogicKey = "promotions.apply"

type promotionsApplyPolicy struct {
	MaxTotalDiscountPct float64
	AutoApply           bool
	UsedLogic           bool
}

func evaluatePromotionsApplyPolicy(
	ctx context.Context,
	cartTotal float64,
	channel, customerGroupID string,
	itemCount float64,
) promotionsApplyPolicy {
	fallback := promotionsApplyPolicy{
		MaxTotalDiscountPct: 50,
		AutoApply:           true,
	}
	if channel == "" {
		channel = "pos"
	}

	r := logicinvoke.Resolve(ctx, promotionsApplyLogicKey, map[string]any{
		"cart_total":        cartTotal,
		"channel":           channel,
		"customer_group_id": customerGroupID,
		"item_count":        itemCount,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return fallback
	}
	if r.Error != "" || len(r.Output) == 0 {
		// A published rule that fails gives no discount (as the stacking and
		// discount-approval rules do), rather than every promotion.
		return promotionsApplyPolicy{UsedLogic: true}
	}

	out := promotionsApplyPolicy{MaxTotalDiscountPct: 50, AutoApply: true, UsedLogic: true}
	if v, ok := conv.AsFloat64(r.Output["max_total_discount_pct"]); ok && v >= 0 && !math.IsInf(v, 0) {
		out.MaxTotalDiscountPct = v
	}
	if v, ok := r.Output["auto_apply"].(bool); ok {
		out.AutoApply = v
	}
	return out
}
