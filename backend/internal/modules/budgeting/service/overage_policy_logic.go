package service

import (
	"context"
	"log/slog"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const budgetingOveragePolicyLogicKey = "budgeting.overage_policy"

// What budgeting.overage_policy can answer about a document and a budget line.
const (
	overageAllow           = "allow"
	overageWarn            = "warn"
	overageBlock           = "block"
	overageRequireApproval = "require_approval"
)

type budgetOveragePolicy struct {
	// action is empty when the rule names none: the company's setting decides.
	action       string
	warningRatio float64
	usedLogic    bool
	// own is set when the company or its workspace wrote the rule.
	own bool
	// reason is what a rule of the company's own says about the document.
	reason string
}

// ownOverageRule reports whether the company or its workspace wrote the budget
// rule. One that cannot be read counts as none, as a rule that cannot run does.
func ownOverageRule(ctx context.Context) bool {
	own, err := runner.Own(ctx, budgetingOveragePolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "budgeting.company_rule.read_failed", logging.ErrorAttr(err),
			slog.String("logic_key", budgetingOveragePolicyLogicKey))
	}
	return own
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
	out.usedLogic, out.own = true, r.Source.Own()
	if action, ok := logicinvoke.StringOutput(r.Output, "action"); ok {
		switch action = strings.ToLower(strings.TrimSpace(action)); action {
		case overageAllow, overageWarn, overageBlock, overageRequireApproval:
			out.action = action
		}
	}
	if ratio, ok := logicinvoke.FloatOutput(r.Output, "warning_ratio"); ok && ratio > 0 && ratio <= 1 {
		out.warningRatio = ratio
	}
	if reason, ok := logicinvoke.StringOutput(r.Output, "reason"); ok && out.own {
		// These two are the words of the platform's example, which the
		// figures already say.
		if reason = strings.TrimSpace(reason); reason != "budget_exceeded" && reason != "budget_warning" {
			out.reason = strings.TrimRight(strings.ReplaceAll(reason, "_", " "), ".")
		}
	}
	return out
}

// explain is msg with the reason the company's rule gives.
func (p budgetOveragePolicy) explain(msg string) string {
	if p.reason == "" {
		return msg
	}
	return msg + " (" + p.reason + ")"
}
