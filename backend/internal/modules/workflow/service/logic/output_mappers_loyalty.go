package logic

import (
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func mapLoyaltyCalculateOutput(input, zenOut map[string]any) map[string]any {
	amount := conv.ToFloat64(input["amount"])
	multiplier := conv.ToFloat64(zenOut["multiplier"])
	if multiplier <= 0 {
		multiplier = 1.0
	}
	tier := StringifyCEL(zenOut["tier"])
	if tier == "" {
		tier = StringifyCEL(input["customer_tier"])
	}
	if tier == "" {
		tier = "bronze"
	}
	points := conv.ToFloat64(zenOut["points_earned"])
	if points <= 0 {
		points = amount * multiplier
	}
	points = math.Round(points*100) / 100
	return map[string]any{
		"points_earned": points,
		"multiplier":    multiplier,
		"tier":          tier,
	}
}
