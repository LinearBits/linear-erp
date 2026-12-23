package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const financeExpensePolicyLogicKey = "finance.expense_policy"

type expensePolicyResult struct {
	autoApprove     bool
	requiresReceipt bool
	usedLogic       bool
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

// evaluateExpensePolicy evaluates the company's finance.expense_policy rule
// before an expense is submitted for approval.
func evaluateExpensePolicy(ctx context.Context, expense map[string]any, hasReceipt bool, amount float64, category, requesterRole string) (expensePolicyResult, error) {
	currency := strings.TrimSpace(crud.Stringify(expense["currency"]))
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
	out := expensePolicyResult{usedLogic: true}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			return out, apperr.Validation("expense does not satisfy company expense policy")
		}
		return out, apperr.Validation(fmt.Sprintf("expense does not satisfy company expense policy (%s)", strings.ReplaceAll(reason, "_", " ")))
	}
	if reqReceipt, found := logicinvoke.BoolOutput(r.Output, "requires_receipt"); found {
		out.requiresReceipt = reqReceipt
	}
	if auto, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = auto
	}
	return out, nil
}
