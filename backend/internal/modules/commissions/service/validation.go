package service

import (
	"context"
	"strings"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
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
	if err := normalizeEarnOn(data); err != nil {
		return err
	}
	if err := requireEarnOn(data); err != nil {
		return err
	}

	return normalizeCommissionRuleStatus(data)
}

// NormalizeCommissionRulePatch normalizes the fields an update sends, before
// they are merged with the stored rule. The channel is checked here, on the
// update's own fields only: a rule saved with a channel no sale carries
// still loads and can be renamed, deactivated or moved to one that pays.
func NormalizeCommissionRulePatch(_ context.Context, data map[string]any) error {
	if err := normalizeSalesChannel(data); err != nil {
		return err
	}
	if err := normalizeEarnOn(data); err != nil {
		return err
	}
	return normalizeRuleFields(data)
}

// NormalizeCommissionRuleUpdate checks a changed rule as a whole.
func NormalizeCommissionRuleUpdate(_ context.Context, data map[string]any) error {
	if strings.EqualFold(strings.TrimSpace(conv.AsString(data["sales_channel"])), salesChannelPOS) &&
		strings.TrimSpace(conv.AsString(data["earn_on"])) != "" {
		return apperr.Validation("a rule for the till does not count invoices; choose the channel Invoices, or leave it blank for both")
	}
	if err := requireEarnOn(data); err != nil {
		return err
	}
	return normalizeRuleFields(data)
}

func normalizeRuleFields(data map[string]any) error {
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

// The channels something is sold in: the till (every sale is rung up on a
// register, service_impl.go saleChannel) and an invoice. A rule names one of
// them, or none to cover both.
const (
	salesChannelPOS     = "pos"
	salesChannelInvoice = "invoice"
)

func normalizeSalesChannel(data map[string]any) error {
	raw, ok := data["sales_channel"]
	if !ok || raw == nil {
		return nil
	}
	switch channel := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); channel {
	case "", "any", "all":
		data["sales_channel"] = ""
	case salesChannelPOS, salesChannelInvoice:
		data["sales_channel"] = channel
	default:
		return apperr.Validation("sales_channel must be pos, invoice, or blank for both: nothing is sold in any other channel, so the rule would never pay")
	}
	return nil
}

// normalizeEarnOn reads when a rule pays for an invoice, blank when invoices do
// not count. A rule for the till alone says nothing about them, so moving one
// there clears it.
func normalizeEarnOn(data map[string]any) error {
	till := data["sales_channel"] == salesChannelPOS
	raw, sent := data["earn_on"]
	if !sent {
		if till {
			data["earn_on"] = nil
		}
		return nil
	}
	switch earnOn := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); earnOn {
	case "":
		data["earn_on"] = nil
	case commissionstypes.EarnOnIssued, commissionstypes.EarnOnPaid:
		if till {
			return apperr.Validation("a rule for the till does not count invoices; choose the channel Invoices, or leave it blank for both")
		}
		data["earn_on"] = earnOn
	default:
		return apperr.Validation("earn_on must be issued or paid, or blank when invoices do not count")
	}
	return nil
}

// requireEarnOn refuses a rule for invoices alone that never pays for one.
func requireEarnOn(rule map[string]any) error {
	if conv.AsString(rule["sales_channel"]) == salesChannelInvoice && strings.TrimSpace(conv.AsString(rule["earn_on"])) == "" {
		return apperr.Validation("choose when an invoice earns: when it is issued, or when it is paid in full")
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
