package service

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval/reach"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// approverReaches refuses an approver whose own limit does not cover the
// request: it stays pending for somebody whose limit does.
func (s *DefaultService) approverReaches(ctx context.Context, approver string, scope tenant.ResolvedScope, payload map[string]any, self bool) error {
	action, _, amount := remoteApprovalBinding(payload)
	step := reach.Step{Action: action, Amount: amount}
	meta, _ := payload["metadata"].(map[string]any)
	if err := s.approverCoversTill(ctx, conv.AsString(meta["register_id"])); err != nil {
		return err
	}
	if pct, ok := conv.AsFloat64(meta["discount_pct"]); ok && meta["discount_pct"] != nil {
		step.DiscountPercent = &pct
	}
	problem, err := reach.Problem(ctx, s.authz, s.deps.CRUD,
		reach.Approver{UserID: approver, TenantID: scope.TenantID, CompanyID: scope.CompanyID, Self: self}, step)
	if err != nil {
		return err
	}
	if problem == "" {
		return nil
	}
	return apperr.Forbidden(problem).WithDetails(map[string]any{"reason": "approver_limit_exceeded"})
}

// approverCoversTill refuses an approver whose role is limited to other
// branches than the till's. A request that names no till is for somebody who
// covers the whole company.
func (s *DefaultService) approverCoversTill(ctx context.Context, registerID string) error {
	branches, limited := plugincaps.BranchLimit(ctx, s.authz, posSessionManageResource, posSessionApproveAction)
	if !limited {
		return nil
	}
	if registerID != "" {
		register, err := s.registers.Get(ctx, registerID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if err == nil && slices.Contains(branches, conv.AsString(register["warehouse_id"])) {
			return nil
		}
	}
	return apperr.Forbidden("This till is in a branch your role does not cover. Ask a manager of that branch.").
		WithDetails(map[string]any{"reason": "other_branch"})
}
