package service

import (
	"cmp"
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const financeExpensePolicyLogicKey = "finance.expense_policy"

type expensePolicyResult struct {
	autoApprove     bool
	requiresReceipt bool
	usedLogic       bool
	// own is set when the company or its workspace wrote the rule.
	own bool
	// reason is what a rule of the company's own says about an expense it allows.
	reason string
}

// expenseHasReceipt reports whether a receipt is on the expense: a file kept
// with it, or a receipt written on the record itself.
func (s *DefaultService) expenseHasReceipt(ctx context.Context, tenantID, companyID string, expense map[string]any) (bool, error) {
	if receiptOnRecord(expense) {
		return true, nil
	}
	files, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.AttachmentsCapability)
	if err != nil || !ok {
		return false, err
	}
	id := crud.Stringify(expense["id"])
	counts, err := files.CountRecordFiles(ctx, tenantID, companyID, "Expense", []string{id})
	return counts[id] > 0, err
}

func receiptOnRecord(expense map[string]any) bool {
	if raw, ok := expense["raw_payload"].(map[string]any); ok && len(conv.AsStringList(raw["receipt_urls"])) > 0 {
		return true
	}
	return strings.TrimSpace(crud.Stringify(expense["receipt_url"])) != "" ||
		strings.TrimSpace(crud.Stringify(expense["attachment_url"])) != "" ||
		strings.TrimSpace(crud.Stringify(expense["receipt_number"])) != ""
}

// evaluateExpensePolicy evaluates the company's finance.expense_policy rule on
// an expense of amount in the company's currency.
func evaluateExpensePolicy(ctx context.Context, currency string, hasReceipt bool, amount float64, category, requesterRole string) (expensePolicyResult, error) {
	r, ok := logicinvoke.ResolveOptional(ctx, financeExpensePolicyLogicKey, map[string]any{
		"category":       strings.TrimSpace(category),
		"amount":         amount,
		"has_receipt":    hasReceipt,
		"requester_role": strings.TrimSpace(requesterRole),
		"currency":       currency,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return expensePolicyResult{}, nil
	}
	out := expensePolicyResult{usedLogic: true, own: r.Source.Own()}
	reason := ruleReason(r.Output, "reason")
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		if reason != "" {
			reason = " (" + reason + ")"
		}
		return out, logicinvoke.Refused(ctx, financeExpensePolicyLogicKey,
			apperr.Validation("expense does not satisfy company expense policy"+reason))
	}
	// The words of the platform's example say no more than the answer itself.
	if out.own && reason != "receipt recommended" && reason != "receipt required" {
		out.reason = reason
	}
	if reqReceipt, found := logicinvoke.BoolOutput(r.Output, "requires_receipt"); found {
		out.requiresReceipt = reqReceipt
	}
	if auto, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = auto
	}
	return out, nil
}

// because is the reason the rule gives, to follow what it is about.
func (p expensePolicyResult) because() string {
	if p.reason == "" {
		return ""
	}
	return " (" + p.reason + ")"
}

// requireReceipt refuses an expense without the receipt a rule of the company's
// own asks for. Under the platform's example a missing receipt only keeps the
// policy from approving a claim by itself.
func (p expensePolicyResult) requireReceipt(ctx context.Context, hasReceipt bool) error {
	if !p.own || !p.requiresReceipt || hasReceipt {
		return nil
	}
	return logicinvoke.Refused(ctx, financeExpensePolicyLogicKey,
		apperr.Validation("This expense needs its receipt"+p.because()+". Attach it, then try again"))
}

// checkPaidExpensePolicy puts an expense that is recorded as already paid to
// the company's own finance.expense_policy rule: whether it is allowed, and
// whether its receipt is there. Who approves such an expense is settled by who
// may record it, so the rule's auto_approve has nothing to add. The decision is
// kept on the expense.
func (s *DefaultService) checkPaidExpensePolicy(ctx context.Context, resolved tenant.ResolvedScope, expense map[string]any, hasReceipt bool) error {
	if !ownRule(ctx, financeExpensePolicyLogicKey) {
		return nil
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	policy, err := evaluateExpensePolicy(ctx, base, hasReceipt, expenseAmount(expense), crud.Stringify(expense["category"]), requesterRole(ctx, resolved))
	if err != nil {
		return err
	}
	if err := policy.requireReceipt(ctx, hasReceipt); err != nil {
		return err
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(expense["raw_payload"], decisions.List()); ok {
		expense["raw_payload"] = raw
	}
	return nil
}

// requesterRole is the role an expense is judged by. It comes from the
// signed-in caller, never from the request: otherwise somebody could name a
// role whose expenses the rule approves by itself.
func requesterRole(ctx context.Context, resolved tenant.ResolvedScope) string {
	return cmp.Or(resolved.Role, tenant.FromContext(ctx).Role)
}
