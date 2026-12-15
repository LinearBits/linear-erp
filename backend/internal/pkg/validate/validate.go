// Package validate provides shared map-payload field and status normalization
// helpers for module CRUD BeforeCreate/BeforeUpdate hooks.
package validate

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// RequireTrimmedString reads, trims, and stores data[key]. Returns validation
// error with message when empty.
func RequireTrimmedString(data map[string]any, key, message string) (string, error) {
	if data == nil {
		return "", apperr.Validation(message)
	}
	v := strings.TrimSpace(conv.AsString(data[key]))
	if v == "" {
		return "", apperr.Validation(message)
	}
	data[key] = v
	return v, nil
}

// NormalizeStatusWithMessage validates status with a custom invalid message.
func NormalizeStatusWithMessage(data map[string]any, allowed []string, defaultStatus string, isUpdate bool, invalidMsg string) error {
	if data == nil {
		return nil
	}
	if isUpdate {
		if _, ok := data["status"]; !ok {
			return nil
		}
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
	if status == "" {
		if isUpdate {
			msg := strings.TrimSpace(invalidMsg)
			if msg == "" {
				msg = "invalid status"
			}
			return apperr.Validation(msg)
		}
		status = strings.ToLower(strings.TrimSpace(defaultStatus))
	}
	for _, a := range allowed {
		if status == strings.ToLower(strings.TrimSpace(a)) {
			data["status"] = status
			return nil
		}
	}
	msg := strings.TrimSpace(invalidMsg)
	if msg == "" {
		msg = "invalid status"
	}
	return apperr.Validation(msg)
}

// RequireNonNegativeFloat parses data[key] as float64 when present.
// Missing key returns (0, false, nil). Present but invalid/negative returns error.
func RequireNonNegativeFloat(data map[string]any, key, message string) (float64, bool, error) {
	if data == nil {
		return 0, false, nil
	}
	if _, ok := data[key]; !ok {
		return 0, false, nil
	}
	v, ok := conv.AsFloat64(data[key])
	if !ok || v < 0 {
		return 0, false, apperr.Validation(message)
	}
	data[key] = v
	return v, true, nil
}

// RequirePositiveFloat parses data[key] as float64 when present.
// Missing key returns (0, false, nil). Present but invalid/non-positive returns error.
func RequirePositiveFloat(data map[string]any, key, message string) (float64, bool, error) {
	if data == nil {
		return 0, false, nil
	}
	if _, ok := data[key]; !ok {
		return 0, false, nil
	}
	v, ok := conv.AsFloat64(data[key])
	if !ok || v <= 0 {
		return 0, false, apperr.Validation(message)
	}
	data[key] = v
	return v, true, nil
}

// RequirePositiveFloatPresent requires the key and a positive float.
func RequirePositiveFloatPresent(data map[string]any, key, message string) (float64, error) {
	v, ok, err := RequirePositiveFloat(data, key, message)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, apperr.Validation(message)
	}
	return v, nil
}

// OptionalNonNegative writes a non-negative number into data[field] when the
// field is present. A missing or nil field is left unchanged.
func OptionalNonNegative(data map[string]any, field string) (float64, bool, error) {
	v, ok := data[field]
	if !ok || v == nil {
		return 0, false, nil
	}
	value, ok := conv.AsFloat64(v)
	if !ok || value < 0 {
		return 0, false, apperr.Validation(field + " must be a non-negative number")
	}
	data[field] = value
	return value, true, nil
}
