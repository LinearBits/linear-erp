package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// salePricing is how the company prices a sale: in its base currency
// (companies.currency, rounded to that currency's minor units) and with or
// without tax in its prices (companies.prices_include_tax).
type salePricing struct {
	Currency         string
	PricesIncludeTax bool
}

func (s *DefaultService) companySalePricing(ctx context.Context, tenantID, companyID string) (salePricing, error) {
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return salePricing{}, err
	}
	if company == nil || conv.AsString(company["tenant_id"]) != tenantID {
		return salePricing{}, apperr.NotFound("Company", companyID)
	}
	return salePricing{
		Currency:         conv.AsString(company["currency"]),
		PricesIncludeTax: conv.ToBool(company["prices_include_tax"]),
	}, nil
}

// resolveSalePricing labels the sale with the company base currency and its
// tax-inclusive setting. Checkout prices every line from the catalog, i.e. in
// the base currency, so a client label other than the base is refused.
func (s *DefaultService) resolveSalePricing(ctx context.Context, p saleParams) (saleParams, error) {
	pricing, err := s.companySalePricing(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return p, err
	}
	if client := saleCurrencyOrDefault(p.Currency); client != "" && client != pricing.Currency {
		return p, apperr.Validation(fmt.Sprintf(
			"sale currency %s does not match the company base currency %s (prices are in the base currency)", client, pricing.Currency))
	}
	p.Currency = pricing.Currency
	p.PricesIncludeTax = pricing.PricesIncludeTax
	return p, nil
}

// saleRound rounds a sale amount to the minor units of the sale currency.
func saleRound(p saleParams, v float64) float64 {
	return money.Round(v, money.Decimals(p.Currency))
}

// saleMinor is a sale amount in minor units of the sale currency.
func saleMinor(p saleParams, v float64) int64 {
	return money.ToMinor(v, money.Decimals(p.Currency))
}

// saleRowDecimals is the minor-unit decimals of a stored sale's currency.
func saleRowDecimals(sale map[string]any) int {
	return money.Decimals(saleCurrency(sale))
}

// saleFromMinor is the amount of a count of minor units of the sale currency.
func saleFromMinor(p saleParams, m int64) float64 {
	return money.FromMinor(m, money.Decimals(p.Currency))
}
