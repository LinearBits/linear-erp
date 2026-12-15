package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var commissionRuleRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}
var commissionEntryRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "employee_id", Message: "employee_id is required"},
}

// NormalizeCommissionRuleCreate validates and normalizes fields for a CommissionRule.
func NormalizeCommissionRuleCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, commissionRuleRequiredStrings, false); err != nil {
		return err
	}

	commissionType, err := normalizeCommissionType(data, true)
	if err != nil {
		return err
	}

	if err := normalizeRatePercent(data, commissionType); err != nil {
		return err
	}

	if err := normalizeSalesChannel(data); err != nil {
		return err
	}

	return normalizeCommissionRuleStatus(data)
}

// NormalizeCommissionRulePatch normalizes the fields an update sends, before
// they are merged with the stored rule. The channel is checked here, on the
// update's own fields only: a rule saved with a channel no sale carries
// still loads and can be renamed, deactivated or moved to one that pays.
func NormalizeCommissionRulePatch(ctx context.Context, data map[string]any) error {
	if err := normalizeSalesChannel(data); err != nil {
		return err
	}
	return NormalizeCommissionRuleUpdate(ctx, data)
}

func NormalizeCommissionRuleUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, commissionRuleRequiredStrings, true); err != nil {
		return err
	}
	commissionType, err := normalizeCommissionType(data, false)
	if err != nil {
		return err
	}
	if err := normalizeRatePercent(data, commissionType); err != nil {
		return err
	}
	return normalizeCommissionRuleStatusUpdate(data)
}

// NormalizeCommissionEntryCreate validates and normalizes fields for a CommissionEntry.
func NormalizeCommissionEntryCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, commissionEntryRequiredStrings, false); err != nil {
		return err
	}

	if err := normalizeManualAmount(data); err != nil {
		return err
	}

	return normalizeCommissionEntryStatus(data)
}

func NormalizeCommissionEntryUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, commissionEntryRequiredStrings, true); err != nil {
		return err
	}
	if _, ok := data["commission_amount"]; ok {
		if err := normalizeManualAmount(data); err != nil {
			return err
		}
	}
	return normalizeCommissionEntryStatusUpdate(data)
}

// normalizeManualAmount checks the amount of an entry entered by hand (a
// generic create is always a manual adjustment, and only a manual entry's
// amount can be edited). It may be negative: that takes back commission
// paid in error. Zero adjusts nothing.
func normalizeManualAmount(data map[string]any) error {
	raw := data["commission_amount"]
	if raw == nil {
		return apperr.Validation("commission_amount is required")
	}
	if str, isStr := raw.(string); isStr && strings.TrimSpace(str) == "" {
		return apperr.Validation("commission_amount is required")
	}
	amount, ok := conv.AsFloat64(raw)
	if !ok {
		return apperr.Validation("commission_amount must be a valid number")
	}
	if amount == 0 {
		return apperr.Validation("commission_amount cannot be zero; enter a negative amount to take commission back")
	}
	data["commission_amount"] = amount
	return nil
}

// salesChannelPOS is the one channel a sale is recorded in: every sale is
// rung up on a register (service_impl.go saleChannel). A rule names it, or
// no channel to match every sale.
const salesChannelPOS = "pos"

func normalizeSalesChannel(data map[string]any) error {
	raw, ok := data["sales_channel"]
	if !ok || raw == nil {
		return nil
	}
	switch channel := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); channel {
	case "", "any", "all":
		data["sales_channel"] = ""
	case salesChannelPOS:
		data["sales_channel"] = channel
	default:
		return apperr.Validation("sales_channel must be pos, or blank for any channel: sales are only recorded at the till, so a rule for another channel would never pay")
	}
	return nil
}

func normalizeCommissionType(data map[string]any, defaultMissing bool) (string, error) {
	commissionType := strings.ToLower(strings.TrimSpace(conv.AsString(data["commission_type"])))
	if commissionType == "" {
		if !defaultMissing {
			if _, ok := data["commission_type"]; ok {
				return "", apperr.Validation("invalid commission_type")
			}
			return "", nil
		}
		commissionType = "percentage"
	}
	switch commissionType {
	case "percentage", "fixed_amount", "tiered":
		data["commission_type"] = commissionType
	default:
		return "", apperr.Validation("invalid commission_type")
	}
	return commissionType, nil
}

func normalizeRatePercent(data map[string]any, commissionType string) error {
	val, ok := data["rate_percent"]
	if !ok || val == nil {
		return nil
	}
	if str, isStr := val.(string); isStr && strings.TrimSpace(str) == "" {
		delete(data, "rate_percent")
		return nil
	}
	fVal, okFloat := conv.AsFloat64(val)
	if !okFloat {
		return apperr.Validation("rate_percent must be a valid number")
	}
	if fVal < 0 {
		return apperr.Validation("rate_percent cannot be negative")
	}
	if commissionType == "percentage" && fVal > 100 {
		return apperr.Validation("rate_percent cannot exceed 100 for percentage commission")
	}
	data["rate_percent"] = fVal
	return nil
}

var commissionRuleStatuses = []string{"draft", "active", "inactive"}

var commissionEntryStatuses = []string{"pending", "approved", "paid", "voided"}

func normalizeCommissionRuleStatus(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: commissionRuleStatuses, Default: "draft", Message: "invalid commission rule status"}, false)
}

func normalizeCommissionRuleStatusUpdate(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: commissionRuleStatuses, Default: "", Message: "invalid commission rule status"}, true)
}

func normalizeCommissionEntryStatus(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: commissionEntryStatuses, Default: "pending", Message: "invalid commission entry status"}, false)
}

func normalizeCommissionEntryStatusUpdate(data map[string]any) error {
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: commissionEntryStatuses, Default: "", Message: "invalid commission entry status"}, true)
}
