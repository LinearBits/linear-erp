package route

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// defaultApprovalRoute routes a record of entityType to the roles that decide
// it when no rule names approvers (approvalchain.DefaultApproverRoles).
func defaultApprovalRoute(ctx context.Context, entityType string) ApprovalRouteResult {
	roles := approvalchain.DefaultApproverRoles(ctx, entityType)
	out := ApprovalRouteResult{PrimaryApproverRole: roles[0], ApproverChain: roles}
	if len(roles) > 1 {
		out.SecondaryApproverRole = roles[1]
	}
	return out
}

func mapApprovalRouteOutput(ctx context.Context, entityType string, raw map[string]any) ApprovalRouteResult {
	out := ApprovalRouteResult{UsedLogic: true}
	if v, ok := raw["auto_approve"]; ok {
		out.AutoApprove = coerceBool(ctx, "auto_approve", v)
	}
	out.PrimaryApproverRole = coerceRole(ctx, "primary_approver_role", raw["primary_approver_role"])
	out.SecondaryApproverRole = coerceRole(ctx, "secondary_approver_role", raw["secondary_approver_role"])
	out.ApproverChain = buildApproverChain(out.PrimaryApproverRole, out.SecondaryApproverRole)
	if len(out.ApproverChain) == 0 {
		fallback := defaultApprovalRoute(ctx, entityType)
		out.PrimaryApproverRole, out.SecondaryApproverRole = fallback.PrimaryApproverRole, fallback.SecondaryApproverRole
		out.ApproverChain = fallback.ApproverChain
	}
	return out
}

// buildApproverChain lists the distinct approver roles a rule named, primary first.
func buildApproverChain(primary, secondary string) []string {
	chain := make([]string, 0, 2)
	if primary != "" {
		chain = append(chain, primary)
	}
	if secondary != "" && secondary != primary {
		chain = append(chain, secondary)
	}
	return chain
}
