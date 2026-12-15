package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Module-local extended-logic hooks: static Go defaults (usedLogic=false) until
// catalog keys are published — see workflow/logic/catalog (BE-068).

// EvaluatePromotionsGiftCardRules evaluates gift card promotion rules via logic.
func EvaluatePromotionsGiftCardRules(ctx context.Context, cardValue, orderTotal float64) (allowed bool, usedLogic bool) {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePromotionsGiftCardRules")
	defer span.End()
	out, ok := logicinvoke.EvaluateExtended(ctx, "promotions.gift_card.rules", map[string]any{
		"card_value": cardValue, "order_total": orderTotal,
	})
	if !ok {
		return true, false
	}
	if v, ok := out["allowed"].(bool); ok {
		return v, true
	}
	return true, true
}
