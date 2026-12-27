package service

import (
	"context"
	"strings"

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
	// Own marks the answer of a rule the company wrote.
	Own bool
}

const (
	returnReasonChangeOfMind = "change_of_mind"
	returnReasonOther        = "other"
)

// returnReasonCodes name the reasons the till offers, and the spellings other
// clients send, in the word a rule compares.
var returnReasonCodes = map[string]string{
	"change_of_mind":        returnReasonChangeOfMind,
	"changed_mind":          returnReasonChangeOfMind,
	"changed_my_mind":       returnReasonChangeOfMind,
	"customer_changed_mind": returnReasonChangeOfMind,
	"wrong_size_or_variant": "wrong_item",
	"wrong_item":            "wrong_item",
	"wrong_size":            "wrong_item",
	"wrong_variant":         "wrong_item",
	"defective":             "defective",
	"damaged":               "damaged",
	"damaged_in_transit":    "damaged",
	"not_as_described":      "not_as_described",
	"final_sale":            "final_sale",
}

var returnReasonBreaks = strings.NewReplacer(" ", "_", "-", "_")

// returnReasonCode is the return reason in one word, returnReasonOther for a
// text somebody typed and "" for none.
func returnReasonCode(reason string) string {
	key := returnReasonBreaks.Replace(strings.ToLower(strings.TrimSpace(reason)))
	if code, ok := returnReasonCodes[key]; ok || key == "" {
		return code
	}
	return returnReasonOther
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
	code := returnReasonCode(reason)
	if code == returnReasonChangeOfMind {
		// The return itself sends the code, so the till's preview does too.
		reason = code
	}
	r := logicinvoke.Resolve(ctx, posReturnPolicyLogicKey, map[string]any{
		"sale_age_days":                 saleAgeDays,
		"reason":                        reason,
		"reason_code":                   code,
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

	out := posReturnPolicyResult{Allowed: true, RestockingFeePct: -1, UsedLogic: true, Own: r.Source.Own()}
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
