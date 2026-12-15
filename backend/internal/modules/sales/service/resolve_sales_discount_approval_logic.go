package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const salesDiscountApprovalLogicKey = "sales.discount_approval"

type SalesDiscountApprovalResult struct {
	RequiresManager bool
	AutoApprove     bool
	RejectionReason string
	UsedLogic       bool
}

func EvaluateSalesDiscountApproval(
	ctx context.Context,
	discountPct float64,
	role string,
	saleTotal float64,
) SalesDiscountApprovalResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluateSalesDiscountApproval")
	defer span.End()
	if role == "" {
		role = tenant.EffectiveRole(ctx, "cashier")
	}
	// A till session's role is its PIN tier marker; the rules name ERP roles.
	role = tenant.PolicyRole(role)

	r := logicinvoke.Resolve(ctx, salesDiscountApprovalLogicKey, map[string]any{
		"discount_pct": discountPct,
		"role":         role,
		"sale_total":   saleTotal,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return SalesDiscountApprovalResult{AutoApprove: true}
	}
	if r.Error != "" || len(r.Output) == 0 {
		// Logic engine was configured but errored — require manager approval so
		// EvaluateSalesDiscountApprovalStrict (used on the money path) denies the discount.
		return SalesDiscountApprovalResult{AutoApprove: false, RequiresManager: true}
	}

	out := SalesDiscountApprovalResult{AutoApprove: true, UsedLogic: true}
	if v, ok := r.Output["requires_manager"].(bool); ok {
		out.RequiresManager = v
	}
	if v, ok := r.Output["auto_approve"].(bool); ok {
		out.AutoApprove = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

// EvaluateSalesDiscountApprovalStrict is the FAIL-CLOSED variant used on the core
// money path (processSaleTransaction / reconcileSaleTotals). Unlike
// EvaluateSalesDiscountApproval — whose AutoApprove:true fallback is appropriate for
// the advisory plugin port — this variant must NOT auto-approve an over-limit
// discount when the logic engine is unavailable or no sales.discount_approval tables
// are configured. In those cases it returns AutoApprove:false so the caller denies
// the over-limit discount rather than trusting the client. It only returns
// AutoApprove:true when configured logic explicitly auto-approves.
func EvaluateSalesDiscountApprovalStrict(
	ctx context.Context,
	discountPct float64,
	role string,
	saleTotal float64,
) SalesDiscountApprovalResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluateSalesDiscountApprovalStrict")
	defer span.End()
	denied := SalesDiscountApprovalResult{AutoApprove: false, RequiresManager: true}
	res := EvaluateSalesDiscountApproval(ctx, discountPct, role, saleTotal)
	if !res.UsedLogic {
		return denied
	}
	return res
}
