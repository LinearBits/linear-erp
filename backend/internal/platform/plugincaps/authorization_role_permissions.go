package plugincaps

import (
	"context"
	"strings"
)

// RolePermissionResolver is an optional extension of AuthorizationPort that
// resolves the effective permissions for an explicit role, with no UserRole
// lookup. POS cashier login uses it to resolve a standalone (pos_role-only)
// cashier's permissions without importing platform/authcore directly.
//
// Consumers must type-assert an AuthorizationPort to this interface and treat a
// failed assertion (or empty result) as "no extra permissions" (fail-closed).
type RolePermissionResolver interface {
	// EffectivePermissionsForRole returns the resource→action→granted map for
	// the given role/roleID/baseRoleType.
	EffectivePermissionsForRole(ctx context.Context, role, roleID, baseRoleType string) map[string]map[string]bool
}

// PermissionSliceToMap converts a flat ["resource:action", ...] permission list
// (the shape returned by AuthorizationPort.GetPermissions) into the nested
// resource→action→granted map used by bootstrap effectivePermissions and the
// frontend permission-decision policy (resolveServerEffectivePermission).
//
// Entries without a single ':' separator, or with an empty resource or action,
// are skipped. Resources never contain ':', so the split is unambiguous.
func PermissionSliceToMap(perms []string) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(perms))
	for _, p := range perms {
		resource, action, ok := strings.Cut(p, ":")
		if !ok || resource == "" || action == "" {
			continue
		}
		row := out[resource]
		if row == nil {
			row = make(map[string]bool, 1)
			out[resource] = row
		}
		row[action] = true
	}
	return out
}
