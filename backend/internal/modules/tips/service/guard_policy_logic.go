package service

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const tipsGuardPolicyLogicKey = "tips.guard_policy"

type tipGuardPolicyResult struct {
	allowed          bool
	requiresApproval bool
	maxTipPct        float64
	reason           string
	usedLogic        bool
	// own: the company wrote the rule. A payout waits for approval only then;
	// the default's threshold is the example they start from.
	own bool
	err error
}

// EvaluateTipGuardPolicy checks checkout tip percentages and tip payout
// thresholds against the tips.guard_policy decision table.
func EvaluateTipGuardPolicy(ctx context.Context, operation string, tipAmount, saleTotal, payoutAmount float64) tipGuardPolicyResult {
	var tipPct float64
	if saleTotal > 0 && tipAmount > 0 {
		tipPct = (tipAmount / saleTotal) * 100
	}
	r, ok := logicinvoke.ResolveOptional(ctx, tipsGuardPolicyLogicKey, map[string]any{
		"operation":     strings.ToLower(strings.TrimSpace(operation)),
		"tip_amount":    max(tipAmount, 0),
		"sale_total":    max(saleTotal, 0),
		"tip_pct":       max(tipPct, 0),
		"payout_amount": max(payoutAmount, 0),
	})
	if ok && r.Error != "" {
		own, ownErr := runner.Own(ctx, tipsGuardPolicyLogicKey)
		if r.Source.Own() || ownErr != nil || own {
			return tipGuardPolicyResult{
				own: true,
				err: apperr.ServiceUnavailable("the company tips policy could not be evaluated; fix it or turn it off before paying tips"),
			}
		}
		return tipGuardPolicyResult{allowed: true}
	}
	if !ok || !r.UsedLogic {
		return tipGuardPolicyResult{allowed: true}
	}
	out := tipGuardPolicyResult{allowed: true, usedLogic: true, own: r.Source.Own()}
	if v, found := logicinvoke.BoolOutput(r.Output, "allowed"); found {
		out.allowed = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = v
	}
	if v, found := logicinvoke.FloatOutput(r.Output, "max_tip_pct"); found && v >= 0 {
		out.maxTipPct = v
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = reason
	}
	return out
}
