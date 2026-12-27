package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// errRejectionReason: a rejection goes back to the requester, who needs to know
// why.
var errRejectionReason = apperr.Validation("enter the reason for rejecting this request")

// decideApprovalRequest is decideApprovalRequest's payload.
type decideApprovalRequest struct {
	ApprovalID string `json:"approval_id"`
	// Decision is approved or rejected; a company administrator may also
	// cancel a request nobody will decide.
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// registerApprovalDecision registers decideApprovalRequest: an approver's
// decision on an approval request, from the Approvals inbox. Deciding is
// approvalworkflow:approve, which approvers hold without the right to edit
// requests; the request's own rules (approvalRequests.normalizeUpdate and the
// row policy) then check that the caller decides it: a named approver, the
// approver of the chain stage it waits at, never the requester; and that a
// cancellation comes from a company administrator (or the requester).
func registerApprovalDecision(registry *functions.Registry, requests func() crud.Service) {
	functions.RegisterTyped(registry, "decideApprovalRequest",
		func(ctx context.Context, req decideApprovalRequest) (map[string]any, error) {
			id := strings.TrimSpace(req.ApprovalID)
			if id == "" {
				return nil, apperr.Validation("approval_id is required")
			}
			decision := strings.ToLower(strings.TrimSpace(req.Decision))
			if decision != route.ApprovalApproved && decision != route.ApprovalRejected && decision != route.ApprovalCancelled {
				return nil, apperr.Validation("decision must be approved, rejected or cancelled")
			}
			svc := requests()
			if svc == nil {
				return nil, apperr.ServiceUnavailable("approval requests are not available")
			}
			reason := strings.TrimSpace(req.Reason)
			if decision == route.ApprovalRejected && reason == "" {
				return nil, errRejectionReason
			}
			patch := map[string]any{"status": decision}
			if reason != "" {
				patch[approvalReasonField] = reason
			}
			return svc.Update(crud.WithModuleWrite(ctx), id, patch)
		},
		functions.WithPermission("approvalworkflow", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "approvalWorkflow", IDKey: "approval_id", ReasonKey: "reason", ActionKey: "decision",
			Actions: []string{route.ApprovalApproved, route.ApprovalRejected, route.ApprovalCancelled},
		}),
	)
}

// decidingRole is the caller's role a decision is recorded under: the one that
// makes them an approver of the request, else the strongest they hold.
func decidingRole(row map[string]any, scope tenant.Scope) string {
	required := route.RequiredApproverRoles(row)
	for _, g := range scope.Grants() {
		if slices.ContainsFunc(required, func(role string) bool {
			return approvalchain.RoleSatisfies(role, g.Role, g.BaseRoleType)
		}) {
			return g.Role
		}
	}
	return scope.Role
}
