package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var depreciationScheduleStatuses = []string{"draft", "active", "posted"}

var depreciationScheduleRequired = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
	{Field: "asset_id", Message: "asset_id is required"},
}

var depreciationScheduleStatusRule = entityplugin.StatusRule{
	Allowed: depreciationScheduleStatuses,
	Default: "draft",
	Message: "invalid status",
}

// NormalizeDepreciationScheduleCreate validates a new schedule. It starts as a
// draft; activateDepreciationSchedule checks it against its asset and
// postDepreciationEntry derives each period's charge from the asset cost,
// salvage value and useful life.
func NormalizeDepreciationScheduleCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, depreciationScheduleRequired, false); err != nil {
		return err
	}
	if _, ok := data["useful_life_months"]; !ok {
		return apperr.Validation("useful_life_months is required")
	}
	if err := normalizeScheduleFields(data, true); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, depreciationScheduleStatusRule, false); err != nil {
		return err
	}
	if data["status"] != "draft" {
		return apperr.Validation("a depreciation schedule starts as a draft; activate it with activateDepreciationSchedule")
	}
	return nil
}

func NormalizeDepreciationScheduleUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, depreciationScheduleRequired, true); err != nil {
		return err
	}
	if err := normalizeScheduleFields(data, false); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, depreciationScheduleStatusRule, true)
}

func normalizeScheduleFields(data map[string]any, isCreate bool) error {
	if err := normalizeMethod(data, isCreate); err != nil {
		return err
	}
	if err := normalizeUsefulLife(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeNonNegativeFloat(data, "salvage_value"); err != nil {
		return err
	}
	// A missing currency is filled with the company base currency by the
	// database; depreciation posts to the base-currency ledger.
	if err := entityplugin.NormalizeCurrency(data, false); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "start_date")
	if raw, ok := data["start_date"]; ok && raw != nil {
		d, err := entityplugin.ParseDateOnly(raw, "start_date")
		if err != nil {
			return err
		}
		data["start_date"] = d.Format("2006-01-02")
	}
	return nil
}

func normalizeMethod(data map[string]any, defaultMissing bool) error {
	method := strings.ToLower(strings.TrimSpace(conv.AsString(data["method"])))
	if method == "" {
		if !defaultMissing {
			if _, ok := data["method"]; ok {
				return apperr.Validation("invalid method")
			}
			return nil
		}
		method = "straight_line"
	}
	switch method {
	case "straight_line", "declining_balance":
		data["method"] = method
	default:
		return apperr.Validation("invalid method")
	}
	return nil
}

func normalizeUsefulLife(data map[string]any) error {
	val, ok := data["useful_life_months"]
	if !ok {
		return nil
	}
	iVal, okInt := conv.AsWholeInt64(val)
	if val == nil || !okInt {
		return apperr.Validation("useful_life_months must be a whole number of months")
	}
	if iVal < 1 {
		return apperr.Validation("useful_life_months must be at least 1")
	}
	data["useful_life_months"] = iVal
	return nil
}
