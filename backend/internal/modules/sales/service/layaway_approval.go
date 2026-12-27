package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordLayaway is what an approval rule calls goods set aside at a till.
const recordLayaway = "layaway"

// refuseUnapprovedLayaway holds goods set aside to the company's own approval
// rule once it names them. The customer stands at the till and cannot wait for
// a request to be decided, so whoever the rule leaves the decision to sets the
// goods aside. A rule without an answer for them holds nothing.
func (s *DefaultService) refuseUnapprovedLayaway(ctx context.Context, currency string, total float64, decimals int) error {
	if !ownRuleNames(ctx, route.ApprovalRouteLogicKey, recordLayaway) {
		return nil
	}
	decided := route.PreviewApprovalRoute(ctx, recordLayaway, "", total, tenant.PolicyRole(tenant.EffectiveRole(ctx, "")))
	if decided.AutoApprove || decided.EngineFailed {
		return nil
	}
	roles, err := approvalchain.LoadRoles(ctx, s.Repo())
	if err != nil {
		return err
	}
	approvers := whoMayApprove(roles, decided.ApproverChain)
	if len(approvers) == 0 {
		approvers = whoMayApprove(roles, approvalchain.DefaultApproverRoles(ctx, recordLayaway))
	}
	scope := tenant.FromContext(ctx)
	names := make([]string, len(approvers))
	for i, approver := range approvers {
		if decidesAs(scope, approver) {
			return nil
		}
		if names[i] = approver.Name; names[i] == "" {
			names[i] = strings.ReplaceAll(approver.Role, "_", " ")
		}
	}
	return logicinvoke.Refused(ctx, route.ApprovalRouteLogicKey, apperr.Forbidden(fmt.Sprintf(
		"Only these roles, and those above them, may set aside goods worth %s %.*f: %s. Ask one of them to do it at this till.",
		currency, decimals, total, strings.Join(names, ", "),
	)))
}

func whoMayApprove(roles approvalchain.Roles, named []string) []approvalchain.Approver {
	var out []approvalchain.Approver
	for _, name := range named {
		if approver, err := approvalchain.ResolveApproverRole(name, roles); err == nil {
			out = append(out, approver)
		}
	}
	return out
}

// decidesAs reports whether a person decides what approver does: they hold the
// role, or one above it. A till session works by the tier of its PIN, so the
// roles of whoever signed in there count as well.
func decidesAs(scope tenant.Scope, approver approvalchain.Approver) bool {
	grants := slices.Clone(scope.Grants())
	if scope.Held != nil {
		grants = append(grants, scope.Held.Person...)
	}
	return slices.ContainsFunc(grants, func(g tenant.RoleGrant) bool {
		names := []string{tenant.PolicyRole(g.Role), g.BaseRoleType}
		if approver.BaseRole == "" {
			return approvalchain.RoleSatisfies(approver.Role, names...)
		}
		// Somebody with only the role that a custom role is based on does not
		// hold the custom role.
		return g.RoleID != "" && strings.EqualFold(g.RoleID, approver.Role) || slices.ContainsFunc(names, func(name string) bool {
			return !strings.EqualFold(strings.TrimSpace(name), approver.BaseRole) && approvalchain.RoleSatisfies(approver.BaseRole, name)
		})
	})
}
