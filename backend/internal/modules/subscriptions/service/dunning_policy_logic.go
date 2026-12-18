package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const subscriptionsDunningPolicyLogicKey = "subscriptions.dunning_policy"

type dunningPolicyResult struct {
	action         string
	graceDays      int
	hasGrace       bool
	notifyCustomer bool
	reason         string
	usedLogic      bool
}

// evaluateSubscriptionDunningPolicy evaluates subscriptions.dunning_policy for
// an overdue subscription renewal.
func evaluateSubscriptionDunningPolicy(ctx context.Context, failedAttempts, daysOverdue int, planAmount float64, billingCycle string) dunningPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, subscriptionsDunningPolicyLogicKey, map[string]any{
		"failed_attempts": float64(max(failedAttempts, 0)),
		"days_overdue":    float64(max(daysOverdue, 0)),
		"plan_amount":     max(planAmount, 0),
		"billing_cycle":   strings.ToLower(strings.TrimSpace(billingCycle)),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return dunningPolicyResult{}
	}
	out := dunningPolicyResult{usedLogic: true}
	if action, found := logicinvoke.StringOutput(r.Output, "action"); found {
		out.action = strings.ToLower(strings.TrimSpace(action))
	}
	if gd, found := logicinvoke.FloatOutput(r.Output, "grace_days"); found && gd >= 0 {
		out.graceDays = int(gd)
		out.hasGrace = true
	}
	if notify, found := logicinvoke.BoolOutput(r.Output, "notify_customer"); found {
		out.notifyCustomer = notify
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = reason
	}
	return out
}

func applyDunningPolicyToPlan(plan *renewalPlan, dunning dunningPolicyResult, daysOverdue int) {
	if plan == nil || !dunning.usedLogic {
		return
	}
	if dunning.hasGrace && daysOverdue < dunning.graceDays {
		return
	}
	switch dunning.action {
	case "cancel":
		plan.Status = "cancelled"
		plan.Periods = nil
	case "suspend":
		plan.Status = "paused"
		plan.Periods = nil
	}
}
