package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyBaseCurrency returns the company base currency (companies.currency);
// every sale is recorded in it.
func (s *DefaultService) companyBaseCurrency(ctx context.Context) (string, error) {
	return s.financeLookup.GetBaseCurrency(ctx, strings.TrimSpace(tenant.FromContext(ctx).CompanyID))
}

func requireCashMinorUnits(amount float64, currency, field string) error {
	if money.Round(amount, money.Decimals(currency)) != amount {
		return apperr.Validation(field + " must be a whole number of the currency's minor units")
	}
	return nil
}
