package service

import (
	"context"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var payrollTaxBracketRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizePayrollTaxBracketCreate validates a tax band: rate is a percent
// (0-100) and up_to, the annual upper bound, is positive or blank for the
// open-ended top band.
func NormalizePayrollTaxBracketCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, payrollTaxBracketRequiredStrings, false); err != nil {
		return err
	}
	if v, ok := data["rate"]; !ok || entityplugin.IsBlank(v) {
		return apperr.Validation("rate is required")
	}
	return normalizePayrollTaxBracketFields(data)
}

// NormalizePayrollTaxBracketUpdate validates a partial tax band update.
func NormalizePayrollTaxBracketUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, payrollTaxBracketRequiredStrings, true); err != nil {
		return err
	}
	if v, ok := data["rate"]; ok && entityplugin.IsBlank(v) {
		return apperr.Validation("rate is required")
	}
	return normalizePayrollTaxBracketFields(data)
}

func normalizePayrollTaxBracketFields(data map[string]any) error {
	if v, ok := data["rate"]; ok {
		rate, okFloat := conv.AsFloat64(v)
		if !okFloat || rate < 0 || rate > 100 {
			return apperr.Validation("rate must be a percentage between 0 and 100")
		}
		data["rate"] = rate
	}
	if v, ok := data["up_to"]; ok {
		if entityplugin.IsBlank(v) {
			data["up_to"] = nil
		} else {
			upTo, okFloat := conv.AsFloat64(v)
			if !okFloat || upTo <= 0 {
				return apperr.Validation("up_to must be a positive number, or blank for no upper limit")
			}
			data["up_to"] = upTo
		}
	}
	if v, ok := data["sort_order"]; ok && v != nil {
		order, okFloat := conv.AsFloat64(v)
		if !okFloat || order != math.Trunc(order) || order < 0 || order > math.MaxInt32 {
			return apperr.Validation("sort_order must be a non-negative whole number")
		}
		data["sort_order"] = int(order)
	}
	return normalizeSalaryComponentActive(data)
}
