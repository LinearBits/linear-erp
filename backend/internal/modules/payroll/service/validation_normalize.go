package service

import (
	"slices"
	"strings"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func normalizeOptionalMoneyField(data map[string]any, field string) (float64, bool, error) {
	v, ok := data[field]
	if !ok || v == nil {
		data[field] = float64(0)
		return 0, false, nil
	}
	value, ok := conv.AsFloat64(v)
	if !ok || value < 0 {
		return 0, false, apperr.Validation(field + " must be a non-negative number")
	}
	data[field] = value
	return value, true, nil
}

func normalizeSalaryComponentType(data map[string]any, defaultMissing bool) error {
	if value, ok := data["component_type"]; ok && value != nil {
		if _, valid := value.(string); !valid {
			return apperr.Validation("invalid component_type")
		}
	}
	componentType := strings.ToLower(strings.TrimSpace(conv.AsString(data["component_type"])))
	if componentType == "" {
		if !defaultMissing {
			if _, ok := data["component_type"]; ok {
				return apperr.Validation("invalid component_type")
			}
			return nil
		}
		componentType = "earning"
	}
	switch componentType {
	case "earning", "deduction", "employer_contribution":
		data["component_type"] = componentType
	default:
		return apperr.Validation("invalid component_type")
	}
	return nil
}

func normalizeSalaryCalculationType(data map[string]any, defaultMissing bool) error {
	if value, ok := data["calculation_type"]; ok && value != nil {
		if _, valid := value.(string); !valid {
			return apperr.Validation("invalid calculation_type")
		}
	}
	calcType := strings.ToLower(strings.TrimSpace(conv.AsString(data["calculation_type"])))
	if calcType == "" {
		if !defaultMissing {
			if _, ok := data["calculation_type"]; ok {
				return apperr.Validation("invalid calculation_type")
			}
			return nil
		}
		calcType = "fixed"
	}
	switch calcType {
	case "fixed", "percentage":
		data["calculation_type"] = calcType
	default:
		return apperr.Validation("invalid calculation_type")
	}
	return nil
}

func normalizeSalaryComponentActive(data map[string]any) error {
	active, hasActive := data["is_active"]
	_, activeIsBool := active.(bool)
	if hasActive && !activeIsBool {
		return apperr.Validation("is_active must be a boolean")
	}
	return nil
}

// normalizeStatutoryCode checks which scheme a component belongs to by law.
// Blank is none (stored as NULL).
func normalizeStatutoryCode(data map[string]any) error {
	raw, ok := data["statutory_code"]
	if !ok {
		return nil
	}
	code := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if code == "" {
		data["statutory_code"] = nil
		return nil
	}
	if !slices.Contains(payrolltypes.StatutoryCodes, code) {
		return apperr.Validation("statutory_code must be one of " + strings.Join(payrolltypes.StatutoryCodes, ", ") + ", or blank")
	}
	data["statutory_code"] = code
	return refuseStatutoryEarning(data)
}

// refuseStatutoryEarning keeps the code to what goes to an authority: an
// earning is the employee's own.
func refuseStatutoryEarning(data map[string]any) error {
	if data["component_type"] == "earning" && strings.TrimSpace(conv.AsString(data["statutory_code"])) != "" {
		return apperr.Validation("a statutory scheme belongs to a deduction or an employer contribution, not to an earning")
	}
	return nil
}

// normalizeDeductBeforeTax checks deduct_before_tax. A new employee social
// insurance deduction that does not say is deducted before tax: in Egypt the
// employee's share reduces taxable pay.
func normalizeDeductBeforeTax(data map[string]any, create bool) error {
	v, ok := data["deduct_before_tax"]
	if ok && v != nil {
		if _, isBool := v.(bool); !isBool {
			return apperr.Validation("deduct_before_tax must be a boolean")
		}
		return nil
	}
	if create {
		data["deduct_before_tax"] = data["component_type"] == "deduction" &&
			(data["statutory_code"] == "social_insurance" || isSocialInsuranceName(conv.AsString(data["name"])))
	}
	return nil
}

func isSocialInsuranceName(name string) bool {
	n := strings.ToLower(name)
	// Arabic: التأمينات الاجتماعية / تأمين اجتماعي, not any تأمين (medical insurance).
	return strings.Contains(n, "social insurance") || (strings.Contains(n, "تأمين") && strings.Contains(n, "اجتماع"))
}

// normalizeSalaryComponentMaxBase checks max_base, the most monthly pay a
// percentage component is worked out on (a social insurance ceiling). Blank
// or 0 is no cap (stored as NULL).
func normalizeSalaryComponentMaxBase(data map[string]any) error {
	raw, ok := data["max_base"]
	if !ok {
		return nil
	}
	if text, isText := raw.(string); raw == nil || (isText && strings.TrimSpace(text) == "") {
		data["max_base"] = nil
		return nil
	}
	value, ok := conv.AsFloat64(raw)
	if !ok || value < 0 || value > 1e12 {
		return apperr.Validation("the pay ceiling must be a positive amount, or blank for none")
	}
	if value == 0 {
		data["max_base"] = nil
		return nil
	}
	data["max_base"] = value
	return nil
}
