package logic

import (
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func mapPOSCheckoutValidateOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"valid":            logicBool(zenOut["valid"]),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapPOSReturnPolicyOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"allowed":            logicBool(zenOut["allowed"]),
		"restocking_fee_pct": conv.ToFloat64(zenOut["restocking_fee_pct"]),
		"rejection_reason":   StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapCommissionsCalculateOutput(zenOut map[string]any) map[string]any {
	amount := conv.ToFloat64(zenOut["commission_amount"])
	if amount == 0 {
		amount = conv.ToFloat64(zenOut["amount"])
	}
	out := map[string]any{
		// The mapper does not know the currency. It only sheds float noise;
		// the commissions module rounds to the company's minor units. Rounding
		// to two decimals here cut the third decimal of a KWD or BHD amount.
		"commission_amount": money.Round(amount, money.MaxDecimals),
	}
	if tier := StringifyCEL(zenOut["tier"]); tier != "" {
		out["tier"] = tier
	}
	if ruleID := StringifyCEL(zenOut["rule_id"]); ruleID != "" {
		out["rule_id"] = ruleID
	}
	return out
}

func mapApprovalRouteOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"auto_approve":            logicBool(zenOut["auto_approve"]),
		"primary_approver_role":   StringifyCEL(zenOut["primary_approver_role"]),
		"secondary_approver_role": StringifyCEL(zenOut["secondary_approver_role"]),
	}
}

func mapPOSSessionOpenOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"allowed":          logicBool(zenOut["allowed"]),
		"require_manager":  logicBool(zenOut["require_manager"]),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapPOSSessionCloseOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"variance_action":  StringifyCEL(zenOut["variance_action"]),
		"require_recount":  logicBool(zenOut["require_recount"]),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapPOSOverringPolicyOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"requires_manager_pin": logicBool(zenOut["requires_manager_pin"]),
		"rejection_reason":     StringifyCEL(zenOut["rejection_reason"]),
	}
}

func mapSalesDiscountApprovalOutput(zenOut map[string]any) map[string]any {
	return map[string]any{
		"requires_manager": logicBool(zenOut["requires_manager"]),
		"auto_approve":     logicBool(zenOut["auto_approve"]),
		"rejection_reason": StringifyCEL(zenOut["rejection_reason"]),
	}
}
