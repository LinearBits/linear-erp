// Package service holds the benefits plugin service layer.
package service

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service validates benefit plans and enrolments and runs their lifecycle.
type Service struct {
	deps pluginkit.ServiceDeps
}

// New constructs the benefits service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{deps: deps}
}

// requireEmployee checks that the employee exists in the caller's company and
// has not left it (terminated or resigned).
func requireEmployee(ctx context.Context, port plugincaps.CRUDPort, id string) error {
	employee, err := port.Get(ctx, "Employee", id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("employee " + id + " was not found in this company")
		}
		return err
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(employee["employment_status"])))
	if employee["deleted_at"] != nil || status == "terminated" || status == "resigned" {
		return apperr.Validation("employee " + id + " is no longer employed")
	}
	return nil
}

const defaultBenefitDecimals = 2

func (s *Service) currencyDecimals(ctx context.Context) (int, error) {
	if s == nil || s.deps.CRUD == nil {
		return defaultBenefitDecimals, nil
	}
	companyID := tenant.FromContext(ctx).CompanyID
	if companyID == "" {
		return defaultBenefitDecimals, nil
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, companyID)
	if err != nil {
		var appErr *apperr.AppError
		if apperr.IsNotFound(err) || (errors.As(err, &appErr) && appErr.Code == apperr.CodeBadRequest && strings.HasPrefix(appErr.Message, "unsupported entity:")) {
			return defaultBenefitDecimals, nil
		}
		return 0, err
	}
	return decimals, nil
}

// normalizeMoney validates a non-negative amount and rounds it half away from
// zero to decimals (2 for USD/EUR, 3 for KWD/BHD/OMR, 0 for JPY). present is
// false when the field is absent or empty.
func normalizeMoney(data map[string]any, field string, decimals int) (value float64, present bool, err error) {
	raw, ok := data[field]
	if !ok || raw == nil {
		return 0, false, nil
	}
	if s, isString := raw.(string); isString && strings.TrimSpace(s) == "" {
		return 0, false, nil
	}
	v, ok := conv.AsFloat64(raw)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false, apperr.Validation(field + " must be a number")
	}
	if v < 0 {
		return 0, false, apperr.Validation(field + " cannot be negative")
	}
	v = roundMoney(v, decimals)
	if v >= 1e12 {
		return 0, false, apperr.Validation(field + " is too large")
	}
	data[field] = v
	return v, true, nil
}

// roundMoney rounds to decimals, half away from zero, on the decimal value
// the client sent (1.005 -> 1.01 at 2 decimals, 1.0005 -> 1.001 at 3 decimals),
// not on its binary approximation.
func roundMoney(v float64, decimals int) float64 {
	if decimals < 0 || decimals > money.MaxDecimals {
		decimals = defaultBenefitDecimals
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(v, 'f', -1, 64))
	if !ok {
		f, _ := factor.Float64()
		return math.Round(v*f) / f
	}
	neg := r.Sign() < 0
	r.Abs(r)
	r.Mul(r, new(big.Rat).SetInt(factor))
	r.Add(r, big.NewRat(1, 2))
	units := new(big.Int).Quo(r.Num(), r.Denom())
	out, _ := new(big.Rat).SetFrac(units, factor).Float64()
	if neg {
		return -out
	}
	return out
}
