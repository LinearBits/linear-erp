package logic

import (
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// mapLoyaltyCalculateOutput answers what the finalize step of the rule does
// (nodes/loyalty): a multiplier or a number of points the table gave counts,
// zero included.
func mapLoyaltyCalculateOutput(input, zenOut map[string]any) map[string]any {
	amount := conv.ToFloat64(input["amount"])
	multiplier, ruled := conv.AsFloat64(zenOut["multiplier"])
	if !ruled || multiplier < 0 {
		multiplier = 1.0
	}
	tier := StringifyCEL(zenOut["tier"])
	if tier == "" {
		tier = StringifyCEL(input["customer_tier"])
	}
	if tier == "" {
		tier = "bronze"
	}
	out := map[string]any{
		"points_earned": math.Round(amount*multiplier*100) / 100,
		"multiplier":    multiplier,
		"tier":          tier,
	}
	if fixed, ruled := conv.AsFloat64(zenOut["points_earned"]); ruled && fixed >= 0 {
		out["points_earned"] = math.Round(fixed*100) / 100
		out["points_fixed"] = true
	}
	return out
}
