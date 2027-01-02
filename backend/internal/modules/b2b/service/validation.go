package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var b2bContractRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "contract_number", Message: "contract_number is required"},
	{Field: "customer_id", Message: "customer_id is required"},
}

var b2bContractStatusRule = entityplugin.StatusRule{
	Allowed: []string{"draft", "active", "terminated"},
	Default: "draft",
	Message: "invalid b2b contract status",
}

var activeInactiveStatusRule = entityplugin.StatusRule{
	Allowed: []string{"active", "inactive"},
	Default: "active",
	Message: "invalid status",
}

func NormalizeB2bContractCreate(_ context.Context, data map[string]any) error {
	return normalizeB2bContract(data, false)
}

func NormalizeB2bContractUpdate(_ context.Context, data map[string]any) error {
	return normalizeB2bContract(data, true)
}

func normalizeB2bContract(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, b2bContractRequiredStrings, isUpdate); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "tier_id")
	if err := entityplugin.NormalizeNonNegativeFloat(data, "contract_value"); err != nil {
		return err
	}
	if err := normalizeB2bCurrency(data, isUpdate); err != nil {
		return err
	}
	if err := entityplugin.NormalizeDatePeriod(data, "start_date", "end_date"); err != nil {
		return err
	}
	if !isUpdate {
		if err := requireDraftOnCreate(data); err != nil {
			return err
		}
	}
	return entityplugin.NormalizeStatusRule(data, b2bContractStatusRule, isUpdate)
}

// requireDraftOnCreate rejects a contract opened already active or terminated.
func requireDraftOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != "draft" {
		return apperr.Validation("b2b contract status must be draft on create; use activate and terminate to advance")
	}
	return nil
}

func NormalizeB2bTierCreate(_ context.Context, data map[string]any) error {
	code := strings.TrimSpace(conv.AsString(data["tier_code"]))
	name := strings.TrimSpace(conv.AsString(data["name"]))
	if code == "" && name == "" {
		return apperr.Validation("tier_code or name is required")
	}
	if code != "" {
		data["tier_code"] = code
	}
	if name != "" {
		data["name"] = name
	}
	return normalizeB2bTierAmounts(data, false)
}

func NormalizeB2bTierUpdate(_ context.Context, data map[string]any) error {
	for _, field := range []string{"tier_code", "name"} {
		val, ok := data[field]
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(conv.AsString(val))
		if trimmed == "" {
			return apperr.Validation(field + " is required")
		}
		data[field] = trimmed
	}
	return normalizeB2bTierAmounts(data, true)
}

func normalizeB2bTierAmounts(data map[string]any, isUpdate bool) error {
	if err := entityplugin.NormalizeNonNegativeFloat(data, "discount_percent"); err != nil {
		return err
	}
	if pct, ok := data["discount_percent"].(float64); ok && pct > 100 {
		return apperr.Validation("discount_percent must be between 0 and 100")
	}
	if err := entityplugin.NormalizeNonNegativeFloat(data, "min_order_amount"); err != nil {
		return err
	}
	if err := normalizeB2bCurrency(data, isUpdate); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, activeInactiveStatusRule, isUpdate)
}

// normalizeB2bCurrency checks a typed currency. A new record may leave it
// blank to take the company currency; an edit may not clear it.
func normalizeB2bCurrency(data map[string]any, isUpdate bool) error {
	raw, supplied := data["currency"]
	if !supplied {
		return nil
	}
	if str, isString := raw.(string); !isUpdate && (raw == nil || (isString && strings.TrimSpace(str) == "")) {
		delete(data, "currency")
		return nil
	}
	return entityplugin.NormalizeCurrency(data, false)
}
