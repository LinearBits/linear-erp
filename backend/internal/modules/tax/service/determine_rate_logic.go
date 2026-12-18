package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// TaxDetermineRateLogicKey is the native decision table for regional,
// exemption, and shipping tax determination.
const TaxDetermineRateLogicKey = "tax.determine_rate"

// TaxRatePolicyResult holds outputs from tax.determine_rate.
type TaxRatePolicyResult struct {
	ApplyZeroTax    bool
	TaxableShipping bool
	RateOverridePct float64
	HasRateOverride bool
	Reason          string
	UsedLogic       bool
}

// EvaluateTaxDetermineRate evaluates tax.determine_rate when configured.
func EvaluateTaxDetermineRate(
	ctx context.Context,
	countryCode, stateCode, channel, productCategory string,
	customerTaxExempt, isShipping bool,
) TaxRatePolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, TaxDetermineRateLogicKey, map[string]any{
		"country_code":        strings.ToUpper(strings.TrimSpace(countryCode)),
		"state_code":          strings.ToUpper(strings.TrimSpace(stateCode)),
		"channel":             strings.ToLower(strings.TrimSpace(channel)),
		"customer_tax_exempt": customerTaxExempt,
		"product_category":    strings.ToLower(strings.TrimSpace(productCategory)),
		"is_shipping":         isShipping,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return TaxRatePolicyResult{TaxableShipping: true}
	}
	out := TaxRatePolicyResult{TaxableShipping: true, UsedLogic: true}
	if v, found := logicinvoke.BoolOutput(r.Output, "apply_zero_tax"); found {
		out.ApplyZeroTax = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "taxable_shipping"); found {
		out.TaxableShipping = v
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "rate_override_pct"); found && v >= 0 {
		out.RateOverridePct = v
		out.HasRateOverride = true
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.Reason = reason
	}
	return out
}
