package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const commissionsClawbackPolicyLogicKey = "commissions.clawback_policy"

type clawbackPolicyResult struct {
	allowed   bool
	pct       float64
	reason    string
	usedLogic bool
}

func evaluateCommissionClawbackPolicy(ctx context.Context, daysSinceSale int, alreadyPaid bool, returnReason string, returnAmount float64) clawbackPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, commissionsClawbackPolicyLogicKey, map[string]any{
		"days_since_sale": float64(max(daysSinceSale, 0)),
		"already_paid":    alreadyPaid,
		"return_reason":   strings.ToLower(strings.TrimSpace(returnReason)),
		"return_amount":   max(returnAmount, 0),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return clawbackPolicyResult{allowed: true, pct: 100}
	}
	out := clawbackPolicyResult{allowed: true, pct: 100, usedLogic: true}
	if v, found := logicinvoke.BoolOutput(r.Output, "clawback_allowed"); found {
		out.allowed = v
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "clawback_pct"); found && pct >= 0 && pct <= 100 {
		out.pct = pct
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = reason
	}
	return out
}
