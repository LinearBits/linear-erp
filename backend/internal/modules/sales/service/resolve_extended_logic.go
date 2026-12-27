package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Module-local extended-logic hooks: static Go defaults (usedLogic=false) until
// catalog keys are published — see workflow/logic/catalog (BE-068).

const giftCardRulesLogicKey = "promotions.gift_card.rules"

// EvaluatePromotionsGiftCardRules evaluates gift card promotion rules via logic.
func EvaluatePromotionsGiftCardRules(ctx context.Context, cardValue, orderTotal float64) (allowed bool, usedLogic bool) {
	allowed, usedLogic, _ = evaluatePromotionsGiftCardRules(ctx, cardValue, orderTotal, "")
	return allowed, usedLogic
}

func evaluatePromotionsGiftCardRules(ctx context.Context, cardValue, orderTotal float64, customerTier string) (allowed bool, usedLogic bool, reason string) {
	ctx, span := observability.StartServiceSpan(ctx, "service.evaluatePromotionsGiftCardRules")
	defer span.End()
	out, ok := logicinvoke.EvaluateExtended(ctx, giftCardRulesLogicKey, map[string]any{
		"card_value":    cardValue,
		"order_total":   orderTotal,
		"customer_tier": customerTier,
	})
	if !ok {
		return true, false, ""
	}
	allowed = true
	if v, found := logicinvoke.BoolOutput(out, "allowed"); found {
		allowed = v
	}
	reason, _ = logicinvoke.StringOutput(out, "reason")
	return allowed, true, reason
}
