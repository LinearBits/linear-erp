package logic

import (
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func mapLoyaltyValidateRedemptionOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"valid":  logicBool(zenOut["valid"]),
		"reason": StringifyCEL(zenOut["reason"]),
	}
}

func mapSalesCreditCheckOutput(input, zenOut map[string]any) map[string]any {
	approved := logicBool(zenOut["approved"])
	remaining := conv.ToFloat64(zenOut["limit_remaining"])
	// Prefer Zen limit_remaining; recompute only when the field is absent.
	if _, hasRemaining := zenOut["limit_remaining"]; !hasRemaining && approved {
		available := conv.ToFloat64(input["available_credit"])
		orderTotal := conv.ToFloat64(input["order_total"])
		remaining = available - orderTotal
	}
	return map[string]any{
		"approved":         approved,
		"limit_remaining":  money.Round(remaining, money.MaxDecimals),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapPromotionsApplyOutput(input, zenOut map[string]any) map[string]any {
	// Field semantics mirror sales/service/mapLogicOutputToApplyPromotions.
	maxPct := conv.ToFloat64(zenOut["max_total_discount_pct"])
	autoApply := true
	if v := zenOut["auto_apply"]; v != nil {
		autoApply = logicBool(v)
	}
	cartTotal := conv.ToFloat64(input["cart_total"])
	if v := conv.ToFloat64(zenOut["cart_total"]); v > 0 {
		cartTotal = v
	}

	totalDiscount := conv.ToFloat64(zenOut["total_discount"])
	if totalDiscount == 0 {
		totalDiscount = conv.ToFloat64(zenOut["discount"])
	}
	// Only float noise is shed: the sales module rounds to the company's
	// minor units, and two decimals cut the third of a KWD or BHD amount.
	totalDiscount = money.Round(totalDiscount, money.MaxDecimals)

	finalTotal := conv.ToFloat64(zenOut["final_total"])
	if finalTotal == 0 && cartTotal > 0 {
		finalTotal = money.Round(cartTotal-totalDiscount, money.MaxDecimals)
	}

	appliedPromotions := []any{}
	if raw, ok := zenOut["applied_promotions"].([]any); ok {
		appliedPromotions = raw
	}

	return map[string]any{
		"max_total_discount_pct": maxPct,
		"auto_apply":             autoApply,
		"cart_total":             cartTotal,
		"total_discount":         totalDiscount,
		"final_total":            finalTotal,
		"applied_promotions":     appliedPromotions,
	}
}

// logicBool reads a table cell as a boolean; anything but true is false.
func logicBool(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return strings.EqualFold(strings.Trim(x, `"`), "true")
	default:
		return strings.EqualFold(fmt.Sprint(x), "true")
	}
}

func mapPromotionsStackPolicyOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"allowed":          logicBool(zenOut["allowed"]),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapPricingResolveOutput(input, zenOut map[string]any) map[string]any {
	qty := conv.ToFloat64(input["quantity"])
	// A price the rule set is kept, zero included (a free item, a 100%
	// promotion); only a rule that sets none, or a negative one, falls back.
	unitPrice, priced := rulePrice(zenOut, "final_price")
	if !priced {
		unitPrice, priced = rulePrice(zenOut, "unit_price")
	}
	if !priced {
		unitPrice = conv.ToFloat64(input["base_price"])
	}
	lineTotal, answered := rulePrice(zenOut, "line_total")
	if !answered {
		lineTotal = unitPrice * qty
	}
	productID, _ := input["product_id"].(string)
	priceSource := StringifyCEL(zenOut["price_source"])
	if priceSource == "" {
		priceSource = "logic_table"
	}
	out := map[string]any{
		"product_id":   productID,
		"final_price":  unitPrice,
		"price_source": priceSource,
		"quantity":     qty,
		"line_total":   lineTotal,
	}
	if v, ok := input["variant_id"].(string); ok && v != "" {
		out["variant_id"] = v
	}
	if bp := conv.ToFloat64(input["base_price"]); bp > 0 {
		out["base_price"] = bp
	}
	return out
}

// rulePrice reads a price the rule output set: ok is false when the key is
// absent or blank, or the value is negative.
func rulePrice(out map[string]any, key string) (float64, bool) {
	raw, set := out[key]
	if !set || raw == nil || StringifyCEL(raw) == "" {
		return 0, false
	}
	price := conv.ToFloat64(raw)
	return price, price >= 0
}

func StringifyCEL(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.Trim(s, `"`)
	}
	return fmt.Sprint(v)
}
