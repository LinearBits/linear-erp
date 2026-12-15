package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const posReturnPolicyLogicKey = "pos.return.policy"

type posReturnPolicyResult struct {
	Allowed          bool
	RestockingFeePct float64
	RejectionReason  string
	UsedLogic        bool
}

func evaluatePOSReturnPolicy(
	ctx context.Context,
	saleAgeDays int,
	reason string,
	itemCount int,
	returnValue float64,
) posReturnPolicyResult {
	// The company's return rules (Settings → POS), attached by the caller.
	rules := possettings.FromContext(ctx)
	r := logicinvoke.Resolve(ctx, posReturnPolicyLogicKey, map[string]any{
		"sale_age_days":                 saleAgeDays,
		"reason":                        reason,
		"item_count":                    itemCount,
		"return_value":                  returnValue,
		"return_window_days":            rules.ReturnWindowDays,
		"return_fee_free_days":          rules.ReturnFeeFreeDays,
		"return_change_of_mind_fee_pct": rules.ReturnChangeOfMindFeePct,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return posReturnPolicyResult{Allowed: true, RestockingFeePct: -1}
	}
	if r.Error != "" || len(r.Output) == 0 {
		// Logic engine was configured but errored — deny the return and require
		// manager override to fail safe.
		// UsedLogic stays true: the caller reads Allowed only for a rule that
		// ran, and would otherwise fall back to the settings window.
		return posReturnPolicyResult{Allowed: false, RestockingFeePct: -1, UsedLogic: true, RejectionReason: "return policy validation unavailable"}
	}

	out := posReturnPolicyResult{Allowed: true, RestockingFeePct: -1, UsedLogic: true}
	if v, ok := r.Output["allowed"].(bool); ok {
		out.Allowed = v
	}
	if v := toFloat64(r.Output["restocking_fee_pct"]); v >= 0 {
		out.RestockingFeePct = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

// EvaluatePOSReturnPolicy runs pos.return.policy when published for the tenant.
func EvaluatePOSReturnPolicy(
	ctx context.Context,
	saleAgeDays int,
	reason string,
	itemCount int,
	returnValue float64,
) posReturnPolicyResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePOSReturnPolicy")
	defer span.End()
	return evaluatePOSReturnPolicy(ctx, saleAgeDays, reason, itemCount, returnValue)
}
