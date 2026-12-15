package entityplugin

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// TrimmedStringRule describes a string field that must be non-empty on create
// and, on update, must be non-empty when supplied.
type TrimmedStringRule struct {
	Field   string
	Message string
}

// NonNegativeFloatRule describes a numeric field that may be omitted but, when
// supplied, must be a valid non-negative number.
type NonNegativeFloatRule struct {
	Field   string
	Message string
}

// StatusRule centralizes the common promoted-entity status validation shape.
type StatusRule struct {
	Allowed []string
	Default string
	Message string
}

// RequireTrimmedStrings enforces required string fields on create and sparse
// non-empty string fields on update.
func RequireTrimmedStrings(data map[string]any, rules []TrimmedStringRule, isUpdate bool) error {
	for _, rule := range rules {
		field := strings.TrimSpace(rule.Field)
		if field == "" {
			continue
		}
		if isUpdate {
			if _, ok := data[field]; !ok {
				continue
			}
		}
		if _, err := validate.RequireTrimmedString(data, field, rule.Message); err != nil {
			return err
		}
	}
	return nil
}

// RequireNonNegativeFloats enforces non-negative numeric fields when supplied.
func RequireNonNegativeFloats(data map[string]any, rules []NonNegativeFloatRule) error {
	for _, rule := range rules {
		field := strings.TrimSpace(rule.Field)
		if field == "" {
			continue
		}
		if _, _, err := validate.RequireNonNegativeFloat(data, field, rule.Message); err != nil {
			return err
		}
	}
	return nil
}

// NormalizeStatusRule applies a create/update status rule while preserving the
// module-specific validation message.
func NormalizeStatusRule(data map[string]any, rule StatusRule, isUpdate bool) error {
	if len(rule.Allowed) == 0 {
		return nil
	}
	defaultStatus := rule.Default
	if isUpdate {
		defaultStatus = ""
	}
	msg := strings.TrimSpace(rule.Message)
	if msg == "" {
		msg = "invalid status"
	}
	return validate.NormalizeStatusWithMessage(data, rule.Allowed, defaultStatus, isUpdate, msg)
}

// NormalizeNullableString trims an optional string field. Missing keys are left
// alone; blank values become nil so generic CRUD stores SQL NULL.
func NormalizeNullableString(data map[string]any, field string) {
	NormalizeNullableStringCase(data, field, false)
}

// NormalizeNullableStringCase is NormalizeNullableString with optional lowercasing.
func NormalizeNullableStringCase(data map[string]any, field string, lower bool) {
	val, ok := data[field]
	if !ok {
		return
	}
	trimmed := strings.TrimSpace(conv.AsString(val))
	if trimmed == "" {
		data[field] = nil
		return
	}
	if lower {
		trimmed = strings.ToLower(trimmed)
	}
	data[field] = trimmed
}

// NormalizeCurrency uppercases the currency field, defaults a missing code to USD on create,
// and requires a 3-letter code when the field is set.
func NormalizeCurrency(data map[string]any, defaultMissing bool) error {
	return NormalizeCurrencyField(data, "currency", defaultMissing)
}

// NormalizeCurrencyField is NormalizeCurrency for a named currency column.
func NormalizeCurrencyField(data map[string]any, field string, defaultMissing bool) error {
	message := field + " must be a 3-letter ISO currency code"
	if raw, present := data[field]; present && raw != nil {
		if _, ok := raw.(string); !ok {
			return apperr.Validation(message)
		}
	}
	currency := strings.ToUpper(strings.TrimSpace(conv.AsString(data[field])))
	if currency == "" {
		if !defaultMissing {
			if _, ok := data[field]; ok {
				return apperr.Validation(message)
			}
			return nil
		}
		currency = "USD"
	}
	if len(currency) != 3 {
		return apperr.Validation(message)
	}
	for _, letter := range currency {
		if letter < 'A' || letter > 'Z' {
			return apperr.Validation(message)
		}
	}
	data[field] = currency
	return nil
}

// NormalizePositiveInt stores a whole integer greater than zero. A missing
// value becomes fallback when useFallback is set; a value that was entered and
// is zero or negative is refused, never silently replaced.
func NormalizePositiveInt(data map[string]any, field string, fallback int, useFallback bool) error {
	val, ok := data[field]
	if !ok || val == nil {
		if useFallback {
			data[field] = fallback
		}
		return nil
	}
	intVal, ok := conv.AsWholeInt(val)
	if !ok {
		return apperr.Validation(field + " must be a valid integer")
	}
	if intVal <= 0 {
		return apperr.Validation(field + " must be greater than zero")
	}
	data[field] = intVal
	return nil
}

// NormalizeNonNegativeFloat stores a non-negative number when the field is set.
// A missing or nil value is left unchanged.
func NormalizeNonNegativeFloat(data map[string]any, field string) error {
	val, ok := data[field]
	if !ok || val == nil {
		return nil
	}
	fVal, okFloat := conv.AsFloat64(val)
	if !okFloat {
		return apperr.Validation(field + " must be a valid number")
	}
	if fVal < 0 {
		return apperr.Validation(field + " cannot be negative")
	}
	data[field] = fVal
	return nil
}
