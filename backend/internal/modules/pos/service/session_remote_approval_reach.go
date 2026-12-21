package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval/reach"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// approverReaches refuses an approver whose own limit does not cover the
// request: it stays pending for somebody whose limit does.
func (s *DefaultService) approverReaches(ctx context.Context, approver string, scope tenant.ResolvedScope, payload map[string]any) error {
	action, _, amount := remoteApprovalBinding(payload)
	step := reach.Step{Action: action, Amount: amount}
	meta, _ := payload["metadata"].(map[string]any)
	if pct, ok := conv.AsFloat64(meta["discount_pct"]); ok && meta["discount_pct"] != nil {
		step.DiscountPercent = &pct
	}
	problem, err := reach.Problem(ctx, s.authz, s.deps.CRUD,
		reach.Approver{UserID: approver, TenantID: scope.TenantID, CompanyID: scope.CompanyID, Self: true}, step)
	if err != nil {
		return err
	}
	if problem == "" {
		return nil
	}
	return apperr.Forbidden(problem).WithDetails(map[string]any{"reason": "approver_limit_exceeded"})
}
