package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// LineTaxes is the tax on each line (see plugincaps.TaxCalculationPort).
func (s *DefaultService) LineTaxes(ctx context.Context, tenantID, companyID string, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LineTaxes")
	defer span.End()
	zone, err := s.repo.GetDefaultZone(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	var rules []*types.TaxRule
	if zone != nil {
		rules, err = s.repo.GetRulesByZone(ctx, tenantID, companyID, zone.ID)
		if err != nil {
			return nil, err
		}
		if err := validateTaxRules(rules); err != nil {
			return nil, err
		}
	}
	return taxLines(rules, zone != nil, lines)
}

// PastLineTaxes is LineTaxes at the rates the company charged before (see
// plugincaps.TaxCalculationPort).
func (s *DefaultService) PastLineTaxes(ctx context.Context, tenantID, companyID string, lines []plugincaps.LineTaxInput, since, until time.Time) ([]plugincaps.PastLineTaxes, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PastLineTaxes")
	defer span.End()
	past, err := s.repo.GetPastRules(ctx, tenantID, companyID, since, until)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.PastLineTaxes, 0, len(past))
	for _, charged := range past {
		if err := validateTaxRules(charged.Rules); err != nil {
			return nil, err
		}
		taxes, err := taxLines(charged.Rules, true, lines)
		if err != nil {
			return nil, err
		}
		out = append(out, plugincaps.PastLineTaxes{From: charged.From, Until: charged.Until, Lines: taxes})
	}
	return out, nil
}

func taxLines(rules []*types.TaxRule, hasZone bool, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, line := range lines {
		if !finiteTaxNumber(line.Net) {
			return nil, apperr.Validation("line net must be finite")
		}
		if line.TaxRate != nil && (!finiteTaxNumber(*line.TaxRate) || *line.TaxRate < 0 || *line.TaxRate > 100) {
			return nil, apperr.Validation("product tax rate must be between zero and 100")
		}
		if !hasZone && line.TaxRate == nil && !strings.EqualFold(strings.TrimSpace(line.TaxCategory), plugincaps.TaxCategoryExempt) {
			return nil, apperr.Validation("company has no default tax zone")
		}
		out[i] = lineTax(rules, line)
		if !finiteTaxNumber(out[i].Tax) || !finiteTaxNumber(out[i].Rate) {
			return nil, apperr.Validation("calculated tax exceeds the supported range")
		}
		for _, rule := range out[i].Rules {
			if !finiteTaxNumber(rule.Tax) {
				return nil, apperr.Validation("calculated rule tax exceeds the supported range")
			}
		}
	}
	return out, nil
}

// TaxRates is the effective rate per tax category (see
// plugincaps.TaxCalculationPort).
func (s *DefaultService) TaxRates(ctx context.Context, tenantID, companyID string) (plugincaps.TaxRateTable, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.TaxRates")
	defer span.End()
	zone, err := s.repo.GetDefaultZone(ctx, tenantID, companyID)
	if err != nil || zone == nil {
		return plugincaps.TaxRateTable{CategoryRates: map[string]float64{}}, err
	}
	rules, err := s.repo.GetRulesByZone(ctx, tenantID, companyID, zone.ID)
	if err != nil {
		return plugincaps.TaxRateTable{}, err
	}
	if err := validateTaxRules(rules); err != nil {
		return plugincaps.TaxRateTable{}, err
	}
	table := rateTable(rules)
	if !finiteTaxNumber(table.DefaultRate) {
		return plugincaps.TaxRateTable{}, apperr.Validation("effective tax rate exceeds the supported range")
	}
	for _, rate := range table.CategoryRates {
		if !finiteTaxNumber(rate) {
			return plugincaps.TaxRateTable{}, apperr.Validation("effective tax rate exceeds the supported range")
		}
	}
	table.HasDefaultZone = true
	return table, nil
}

func finiteTaxNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func validateTaxRules(rules []*types.TaxRule) error {
	for _, rule := range rules {
		if rule == nil || !finiteTaxNumber(rule.Rate) || rule.Rate < 0 || rule.Rate > 100 {
			return apperr.Validation("stored tax rule has an invalid rate")
		}
	}
	return nil
}

func rateTable(rules []*types.TaxRule) plugincaps.TaxRateTable {
	table := plugincaps.TaxRateTable{CategoryRates: map[string]float64{}}
	table.DefaultRate, _ = effectiveRate(rulesFor(rules, ""))
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		if c := strings.TrimSpace(rule.ProductCategory); c != "" && !strings.EqualFold(c, plugincaps.TaxCategoryExempt) {
			table.CategoryRates[c], _ = effectiveRate(rulesFor(rules, c))
		}
	}
	return table
}

// lineTax taxes one line: an exempt category or a zero own rate pays
// nothing. A product's own rate takes precedence over zone rules; otherwise
// the line's category selects the zone rules. A tax-inclusive net has the tax
// backed out.
func lineTax(rules []*types.TaxRule, line plugincaps.LineTaxInput) plugincaps.LineTax {
	net := math.Max(0, line.Net)
	category := strings.TrimSpace(line.TaxCategory)
	if strings.EqualFold(category, plugincaps.TaxCategoryExempt) {
		return plugincaps.LineTax{}
	}
	if line.TaxRate != nil && *line.TaxRate <= 0 {
		return plugincaps.LineTax{}
	}
	if line.TaxRate != nil {
		rate := *line.TaxRate
		tax := net * (rate / taxBase(line, rate))
		out := plugincaps.LineTax{Tax: tax, Rate: rate}
		for _, rule := range rulesFor(rules, category) {
			if rule.Rate == rate {
				out.Rules = []plugincaps.LineTaxRule{{RuleID: rule.ID, Name: rule.Name, Rate: rate, Tax: tax}}
				break
			}
		}
		return out
	}
	applied := rulesFor(rules, category)
	if len(applied) > 0 {
		rate, shares := effectiveRate(applied)
		base := taxBase(line, rate)
		out := plugincaps.LineTax{Tax: net * (rate / base), Rate: rate}
		for i, rule := range applied {
			if shares[i] > 0 {
				out.Rules = append(out.Rules, plugincaps.LineTaxRule{RuleID: rule.ID, Name: rule.Name, Rate: rule.Rate, Tax: net * (shares[i] / base)})
			}
		}
		return out
	}
	return plugincaps.LineTax{}
}

// taxBase is what a line's net is divided by to get its tax per percent of
// rate: 100 when the tax is added on top, 100 + rate when the price includes
// it (the net is then 100 + rate percent of the pre-tax amount).
func taxBase(line plugincaps.LineTaxInput, rate float64) float64 {
	if line.PriceIncludesTax {
		return 100 + rate
	}
	return 100
}

// rulesFor are the rules that tax a line of the category: the general rules
// and the category's own, in priority order.
func rulesFor(rules []*types.TaxRule, category string) []*types.TaxRule {
	var out []*types.TaxRule
	for _, rule := range rules {
		if rule == nil || rule.Rate <= 0 {
			continue
		}
		if c := strings.TrimSpace(rule.ProductCategory); c == "" || strings.EqualFold(c, category) {
			out = append(out, rule)
		}
	}
	return out
}

// effectiveRate is the percent the rules levy together on a net amount, and
// each rule's part of it: a compound rule is levied on the net plus the tax
// of the rules before it.
func effectiveRate(rules []*types.TaxRule) (float64, []float64) {
	shares := make([]float64, len(rules))
	var total float64
	for i, rule := range rules {
		share := rule.Rate
		if rule.IsCompound {
			share += total * rule.Rate / 100
		}
		shares[i] = roundRate(share)
		total = roundRate(total + shares[i])
	}
	return total, shares
}

// roundRate keeps a percent free of binary float noise (14, not
// 14.000000000000002): rates are percents with at most a few decimals.
func roundRate(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
