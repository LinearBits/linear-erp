package logic

import "github.com/LinearBits/linear-erp/internal/pkg/conv"

// EnrichLogicTableInput applies catalog default fields before table evaluation.
func EnrichLogicTableInput(logicKey string, input map[string]any) map[string]any {
	out := make(map[string]any, len(input)+2)
	for k, v := range input {
		out[k] = v
	}
	if logicKey == "pricing.resolve" {
		if _, ok := out["base_price"]; !ok {
			out["base_price"] = 0.0
		}
		if _, ok := out["channel"]; !ok {
			out["channel"] = "api"
		}
	}
	if logicKey == "loyalty.calculate" {
		if _, ok := out["customer_tier"]; !ok {
			out["customer_tier"] = "bronze"
		}
		if _, ok := out["channel"]; !ok {
			out["channel"] = "pos"
		}
	}
	if logicKey == "sales.credit_check" {
		limit := conv.ToFloat64(out["credit_limit"])
		open := conv.ToFloat64(out["open_balance"])
		if _, ok := out["available_credit"]; !ok {
			out["available_credit"] = limit - open
		}
		if _, ok := out["risk_tier"]; !ok {
			out["risk_tier"] = "medium"
		}
	}
	if logicKey == "loyalty.validate_redemption" {
		if _, ok := out["customer_tier"]; !ok {
			out["customer_tier"] = "bronze"
		}
	}
	if logicKey == "promotions.apply" {
		if _, ok := out["channel"]; !ok {
			out["channel"] = "pos"
		}
	}
	if logicKey == "pos.checkout.validate" {
		if _, ok := out["channel"]; !ok {
			out["channel"] = "pos"
		}
		if _, ok := out["amount_received"]; !ok {
			out["amount_received"] = 0.0
		}
		if _, ok := out["customer_id"]; !ok {
			out["customer_id"] = ""
		}
	}
	if logicKey == "pos.return.policy" {
		if _, ok := out["item_count"]; !ok {
			out["item_count"] = 0.0
		}
		if _, ok := out["return_value"]; !ok {
			out["return_value"] = 0.0
		}
	}
	return out
}
