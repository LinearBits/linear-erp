package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const subscriptionsDunningPolicyLogicKey = "subscriptions.dunning_policy"

// What the rule answers as its action.
const (
	dunningRetry   = "retry"
	dunningGrace   = "grace"
	dunningSuspend = "suspend"
	dunningCancel  = "cancel"
)

type dunningPolicyResult struct {
	action         string
	graceDays      int
	hasGrace       bool
	notifyCustomer bool
	resumeWhenPaid bool
	reason         string
	usedLogic      bool
}

// evaluateSubscriptionDunningPolicy asks the company's own
// subscriptions.dunning_policy about a subscription with unpaid invoices. The
// platform's default is an example with days nobody here chose, so it decides
// nothing. retriesMade is how often the rule has had the customer asked to pay
// again (dunningRecord.retriesBefore).
func evaluateSubscriptionDunningPolicy(ctx context.Context, failedAttempts, daysOverdue, retriesMade int, planAmount float64, billingCycle string) dunningPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, subscriptionsDunningPolicyLogicKey, map[string]any{
		"failed_attempts": float64(max(failedAttempts, 0)),
		"days_overdue":    float64(max(daysOverdue, 0)),
		"retries_made":    float64(max(retriesMade, 0)),
		"plan_amount":     max(planAmount, 0),
		"billing_cycle":   strings.ToLower(strings.TrimSpace(billingCycle)),
	})
	if !ok || r.Error != "" || !r.UsedLogic || !r.Source.Own() {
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
	if resume, found := logicinvoke.BoolOutput(r.Output, "resume_when_paid"); found {
		out.resumeWhenPaid = resume
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = reason
	}
	return out
}

// graceEnds is the day from which a subscription is no longer active because
// its oldest unpaid invoice fell due on due, under a rule of the company's own.
// The company's setting (companyGrace) counts where the rule names no days for
// a retry, and where it answers nothing. limited is false for a grace without
// days: the subscription stays active for as long as the rule says so.
func (r dunningPolicyResult) graceEnds(due time.Time, companyGrace int) (day time.Time, limited bool) {
	switch {
	case r.hasGrace:
		return due.AddDate(0, 0, r.graceDays), true
	case r.action == dunningGrace:
		return time.Time{}, false
	case r.action == dunningSuspend || r.action == dunningCancel:
		return due, true
	default:
		return due.AddDate(0, 0, companyGrace+1), true
	}
}

func applyDunningPolicyToPlan(plan *renewalPlan, dunning dunningPolicyResult, daysOverdue int) {
	if plan == nil || !dunning.usedLogic {
		return
	}
	if dunning.hasGrace && daysOverdue < dunning.graceDays {
		return
	}
	switch dunning.action {
	case dunningCancel:
		plan.Status = subscriptionStatusCancelled
		plan.Periods = nil
	case dunningSuspend:
		plan.Status = subscriptionStatusPaused
		plan.Periods = nil
	}
}
