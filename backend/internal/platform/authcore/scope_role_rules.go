package authcore

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NarrowedByRole reports whether an administrator narrowed the records the
// caller reaches with action on resource: every role of theirs that covers it
// is limited to chosen branches or set to their own records. The own-records
// scope a cashier or an employee starts with is not one of these.
func NarrowedByRole(ctx context.Context, resource string, action Action) bool {
	scope := tenant.FromContext(ctx)
	grants := scope.Grants()
	sure := true
	if len(grants) > 1 {
		grants, sure = coveringGrants(ctx, grants, scopedEntityFor(resource), action)
	}
	narrowed := 0
	for _, g := range grants {
		if grantNarrowed(ctx, g, scope.TenantID) {
			narrowed++
		}
	}
	return narrowed > 0 && (narrowed == len(grants) || !sure)
}

func grantNarrowed(ctx context.Context, g tenant.RoleGrant, tenantID string) bool {
	if _, limited := grantBranches(ctx, g, tenantID); limited {
		return true
	}
	policy := LoadRolePolicyForScope(ctx, g.RoleID, g.Role, tenantID)
	if policy == nil || tenant.IsTenantAdminRole(g.Role) {
		return false
	}
	kind, _ := policy.DataScope["type"].(string)
	return strings.EqualFold(strings.TrimSpace(kind), DataScopeOwn)
}

// RoleRecordFilters adds the caller's record scope to filters when an
// administrator narrowed it (NarrowedByRole), for the reads that show every
// record of the company to the roles nobody narrowed.
func RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	action := Action(plugincaps.RecordAction(ctx))
	if action == "" {
		action = ActionView
	}
	if !NarrowedByRole(ctx, entity, action) {
		return filters
	}
	return ApplyDataScopeToFilters(ctx, entity, filters)
}
