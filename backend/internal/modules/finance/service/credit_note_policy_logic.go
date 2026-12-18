package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const financeCreditNotePolicyLogicKey = "finance.credit_note_policy"

type creditNotePolicyResult struct {
	allowed          bool
	requiresApproval bool
	autoApprove      bool
	reason           string
	usedLogic        bool
}

func evaluateCreditNotePolicy(ctx context.Context, creditAmount float64, daysSinceInvoice int, reason string) creditNotePolicyResult {
	scope := tenant.FromContext(ctx)
	r, ok := logicinvoke.ResolveOptional(ctx, financeCreditNotePolicyLogicKey, map[string]any{
		"credit_amount":      max(creditAmount, 0),
		"days_since_invoice": float64(max(daysSinceInvoice, 0)),
		"requester_role":     strings.TrimSpace(scope.Role),
		"reason":             strings.ToLower(strings.TrimSpace(reason)),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return creditNotePolicyResult{allowed: true}
	}
	out := creditNotePolicyResult{allowed: true, usedLogic: true}
	if v, found := logicinvoke.BoolOutput(r.Output, "allowed"); found {
		out.allowed = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = v
	}
	if rsn, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = rsn
	}
	return out
}
