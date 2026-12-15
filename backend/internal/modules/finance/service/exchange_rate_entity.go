package service

import (
	"context"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var currencyCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)

func newExchangeRateService(deps pluginkit.ServiceDeps) *crud.BaseService[map[string]any] {
	return crud.NewBaseServiceFromDeps[map[string]any](crud.EntityConfig{
		EntityName:     "ExchangeRate",
		Module:         "finance",
		EnableRevision: true,
		Validators:     crud.RequireFields("from_currency", "to_currency", "rate", "effective_date"),
		BeforeCreate: func(_ context.Context, data map[string]any) error {
			return normalizeExchangeRateWrite(data, false)
		},
		BeforeUpdate: func(_ context.Context, _ string, data map[string]any) error {
			return normalizeExchangeRateWrite(data, true)
		},
	}, deps)
}

// ExchangeRates is the CRUD service for dated exchange rates.
func (s *DefaultService) ExchangeRates() crud.Service {
	return s.exchangeRates
}

// normalizeExchangeRateWrite upper-cases the currency codes and validates the
// rate and its date. On update only the fields present are checked.
func normalizeExchangeRateWrite(data map[string]any, partial bool) error {
	for _, field := range []string{"from_currency", "to_currency"} {
		v, ok := data[field]
		if !ok {
			if partial {
				continue
			}
			return apperr.Validation(field + " is required")
		}
		code := normalizeCurrencyCode(crud.Stringify(v))
		if !currencyCodePattern.MatchString(code) {
			return apperr.Validation(field + " must be a three-letter ISO currency code")
		}
		data[field] = code
	}
	from, fromOK := data["from_currency"]
	to, toOK := data["to_currency"]
	if fromOK && toOK && from == to {
		return apperr.Validation("from_currency and to_currency must differ")
	}
	if v, ok := data["rate"]; ok || !partial {
		rate := conv.ToFloat64(v)
		if !(rate > 0) || math.IsInf(rate, 0) || math.IsNaN(rate) {
			return apperr.Validation("rate must be a positive number")
		}
		data["rate"] = rate
	}
	if v, ok := data["effective_date"]; ok || !partial {
		s := strings.TrimSpace(crud.Stringify(v))
		if len(s) < 10 {
			return apperr.Validation("effective_date must be a date (YYYY-MM-DD)")
		}
		d, err := time.Parse("2006-01-02", s[:10])
		if err != nil {
			return apperr.Validation("effective_date must be a date (YYYY-MM-DD)")
		}
		data["effective_date"] = d.Format("2006-01-02")
	}
	return nil
}
