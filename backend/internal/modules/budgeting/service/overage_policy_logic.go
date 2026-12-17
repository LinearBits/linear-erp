package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const budgetingOveragePolicyLogicKey = "budgeting.overage_policy"

type budgetOveragePolicy struct {
	action       string
	warningRatio float64
	usedLogic    bool
}

// resolveBudgetOveragePolicy evaluates the company's budgeting.overage_policy
// rule for one budget line. When the rule cannot run, warningRatio stays at
// budgetWarningRatio and action follows the company's hard-stop setting.
func resolveBudgetOveragePolicy(
	ctx context.Context,
	documentType string,
	budgetAmount, committedAmount, documentAmount float64,
	hardStop bool,
) budgetOveragePolicy {
	out := budgetOveragePolicy{warningRatio: budgetWarningRatio}
	if budgetAmount <= 0 {
		return out
	}
	utilizationPct := math.Round((((committedAmount+documentAmount)/budgetAmount)*100)*10000) / 10000
	r, ok := logicinvoke.ResolveOptional(ctx, budgetingOveragePolicyLogicKey, map[string]any{
		"document_type":    strings.TrimSpace(documentType),
		"budget_amount":    budgetAmount,
		"committed_amount": committedAmount,
		"document_amount":  documentAmount,
		"utilization_pct":  utilizationPct,
		"hard_stop":        hardStop,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return out
	}
	out.usedLogic = true
	if action, ok := logicinvoke.StringOutput(r.Output, "action"); ok {
		out.action = strings.ToLower(strings.TrimSpace(action))
	}
	if ratio, ok := logicinvoke.FloatOutput(r.Output, "warning_ratio"); ok && ratio > 0 && ratio <= 1 {
		out.warningRatio = ratio
	}
	return out
}
