package service

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
	// Own is set when the company or its workspace wrote the rule that
	// answered: the platform's example sets no rate on a line.
	Own bool

	source   logicinvoke.Source
	revision int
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
		"product_category":    asRuleSpells(ctx, productCategory),
		"is_shipping":         isShipping,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return TaxRatePolicyResult{TaxableShipping: true}
	}
	out := TaxRatePolicyResult{
		TaxableShipping: true, UsedLogic: true, Own: r.Source.Own(),
		source: r.Source, revision: int(conv.ToFloat64(r.Trace["revision"])),
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "apply_zero_tax"); found {
		out.ApplyZeroTax = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "taxable_shipping"); found {
		out.TaxableShipping = v
	}
	if v, found := conv.AsFloat64(r.Output["rate_override_pct"]); found && v >= 0 {
		if v <= 100 {
			out.RateOverridePct, out.HasRateOverride = v, true
		} else {
			logging.InfraEvent(ctx, slog.LevelWarn, "tax.determine_rate.rate_out_of_range",
				slog.String("logic_key", TaxDetermineRateLogicKey), slog.Float64("rate_override_pct", v))
		}
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.Reason = reason
	}
	return out
}

// asRuleSpells is a tax category as the company's own rule writes it, else in
// small letters. The rates of a tax zone take "Food" and "food" for the same
// category, and the rule engine does not.
func asRuleSpells(ctx context.Context, category string) string {
	category = strings.ToLower(strings.TrimSpace(category))
	if category == "" {
		return ""
	}
	// A rule that cannot be read fails when it is asked, right after this.
	texts, _ := runner.OwnTexts(ctx, TaxDetermineRateLogicKey)
	if slices.Contains(texts, category) {
		return category
	}
	for _, text := range texts {
		if strings.EqualFold(strings.TrimSpace(text), category) {
			return text
		}
	}
	return category
}

// byCompanyRule gives the lines the rates the company's own tax.determine_rate
// rule sets for them. A line stays as it is where the rule sets none or cannot
// run, and so does an exempt one and one with a rate of its own: a till knows
// both without asking. own is false while only the platform's example runs.
func byCompanyRule(ctx context.Context, zone *types.TaxZone, lines []plugincaps.LineTaxInput) (ruled []plugincaps.LineTaxInput, own bool) {
	own, err := runner.Own(ctx, TaxDetermineRateLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "tax.determine_rate.read_failed", logging.ErrorAttr(err),
			slog.String("logic_key", TaxDetermineRateLogicKey))
	}
	if !own {
		return lines, false
	}
	type question struct {
		country, state, channel, category string
		shipping                          bool
	}
	answers := map[question]*float64{}
	ruled = slices.Clone(lines)
	var decided []string
	var last TaxRatePolicyResult
	for i, line := range ruled {
		if isExemptCategory(line.TaxCategory) || line.TaxRate != nil && !line.Shipping {
			continue
		}
		q := question{
			country: line.CountryCode, state: line.StateCode, channel: line.Channel,
			category: strings.ToLower(strings.TrimSpace(line.TaxCategory)), shipping: line.Shipping,
		}
		if q.country == "" && q.state == "" && zone != nil {
			q.country, q.state = zone.CountryCode, zone.StateCode
		}
		if q.channel == "" {
			q.channel = plugincaps.TaxChannelTill
		}
		rate, known := answers[q]
		if !known {
			policy := EvaluateTaxDetermineRate(ctx, q.country, q.state, q.channel, q.category, false, q.shipping)
			var outcome string
			rate, outcome = policy.rate(q.shipping)
			answers[q] = rate
			if rate != nil {
				last = policy
				if !slices.Contains(decided, outcome) {
					decided = append(decided, outcome)
				}
			}
		}
		if rate != nil {
			ruled[i].TaxRate = rate
		}
	}
	if len(decided) > 0 {
		logicinvoke.RecordDecision(ctx, TaxDetermineRateLogicKey, last.source, last.revision, map[string]any{"action": strings.Join(decided, ", ")})
	}
	return ruled, true
}

// rate is the percent the company's own rule sets for a line, and what the
// records it decided on say about it. It is nil where the rule leaves the line
// to the rates of its tax zone.
func (r TaxRatePolicyResult) rate(shipping bool) (*float64, string) {
	pct, outcome := r.RateOverridePct, strconv.FormatFloat(r.RateOverridePct, 'f', -1, 64)+"% tax"
	switch {
	case !r.Own:
		return nil, ""
	case r.ApplyZeroTax, shipping && !r.TaxableShipping:
		pct, outcome = 0, "no tax"
	case !r.HasRateOverride:
		return nil, ""
	}
	if r.Reason != "" {
		outcome = r.Reason
	}
	return &pct, outcome
}

func isExemptCategory(category string) bool {
	return strings.EqualFold(strings.TrimSpace(category), plugincaps.TaxCategoryExempt)
}
