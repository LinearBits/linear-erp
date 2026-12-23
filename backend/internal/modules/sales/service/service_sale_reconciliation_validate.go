package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetSaleTaxRates tells the POS how checkout taxes a line: the rate for a
// line with no rate of its own (the default, and one per tax category with
// rules of its own), whether prices include tax, and the currency whose
// minor units every amount is rounded to.
func (s *DefaultService) GetSaleTaxRates(ctx context.Context, _ struct{}) (map[string]any, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	pricing, err := s.companySalePricing(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	table, err := s.taxCalc.TaxRates(ctx)
	if err != nil {
		return nil, saleTaxError(ctx, err)
	}
	categories := table.CategoryRates
	if categories == nil {
		categories = map[string]float64{}
	}
	return map[string]any{
		"default_rate":       table.DefaultRate,
		"category_rates":     categories,
		"prices_include_tax": pricing.PricesIncludeTax,
		"currency":           pricing.Currency,
	}, nil
}

func saleTaxError(ctx context.Context, err error) error {
	return logging.LogAndReturn(ctx, "sales.tax_validation.failed", err)
}

// saleLineTaxes taxes each line with the tax engine.
func (s *DefaultService) saleLineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	taxes, err := s.taxCalc.LineTaxes(ctx, lines)
	if err != nil {
		return nil, saleTaxError(ctx, err)
	}
	if len(taxes) != len(lines) {
		return nil, fmt.Errorf("tax engine returned %d line taxes for %d lines", len(taxes), len(lines))
	}
	return taxes, nil
}
