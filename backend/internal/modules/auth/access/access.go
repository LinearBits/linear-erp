// Package access holds the rules for which users a caller may act on.
package access

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CanManageUserTarget reports whether the caller may act on targetUserID:
// themselves, or anyone when they may view employees.
func CanManageUserTarget(ctx context.Context, scope tenant.Scope, targetUserID string) bool {
	if targetUserID == "" || scope.UserID == "" {
		return false
	}
	if targetUserID == scope.UserID {
		return true
	}
	return platformauth.HasPermissionCtx(ctx, "employee", platformauth.ActionView)
}

// RequireManagedUserTarget resolves the requested user (the caller when
// empty) and rejects one the caller may not act on.
func RequireManagedUserTarget(ctx context.Context, requested string) (string, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return "", err
	}
	target := requested
	if target == "" {
		target = resolved.UserID
	}
	if !CanManageUserTarget(ctx, resolved.Scope, target) {
		return "", apperr.Forbidden("forbidden: cannot access target user")
	}
	return target, nil
}

// RequireReadableUserTarget is RequireManagedUserTarget for reading an
// account: the caller reads their own without user:view (the session needs
// it), anyone else's needs it.
func RequireReadableUserTarget(ctx context.Context, requested string) (string, error) {
	target, err := RequireManagedUserTarget(ctx, requested)
	if err != nil {
		return "", err
	}
	if target != tenant.FromContext(ctx).UserID {
		if err := platformauth.CheckPermission(ctx, "user", platformauth.ActionView); err != nil {
			return "", err
		}
	}
	return target, nil
}

// RoleRank returns the assignment rank of a role (lower = more privileged),
// falling back to the custom role's base role. Unknown roles rank 999.
func RoleRank(role, baseRole string) int {
	if lvl := platformauth.AssignmentLevel(role); lvl < 999 {
		return lvl
	}
	return platformauth.AssignmentLevel(baseRole)
}

// GrantingRole is the role whose rank bounds what the caller may give, change
// or take away from another person: the strongest of their roles that opened
// the running function. The rank of a role that would not have opened it does
// not count.
func GrantingRole(ctx context.Context) string {
	gate := plugincaps.GateFrom(ctx)
	if gate.Resource == "" {
		return platformauth.AuthorityRole(ctx, "accesscontrol", platformauth.ActionManage)
	}
	return platformauth.AuthorityRole(ctx, gate.Resource, platformauth.Action(gate.Action))
}

// CallerRank is the RoleRank of GrantingRole.
func CallerRank(ctx context.Context) int {
	return RoleRank(GrantingRole(ctx), "")
}

// UserManageableInScope validates the target user belongs to the caller's
// tenant. It uses request context scope only — never the user's stored
// default_company_id, which may differ from the active company context when
// HR admins manage team members across companies in the same tenant.
func UserManageableInScope(ctx context.Context, user *types.User) (tenant.Scope, error) {
	if user == nil {
		return tenant.Scope{}, apperr.Validation("user is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return tenant.Scope{}, err
	}
	// A user with a tenant_id is managed only from a matching tenant context,
	// or by a platform super-user, whose JWT carries no tenant scope by design
	// and who may manage any tenant's user.
	if user.TenantID != "" &&
		user.TenantID != resolved.TenantID &&
		!resolved.IsPlatformSuperUser() {
		return tenant.Scope{}, apperr.Forbidden("forbidden: user tenant mismatch")
	}
	return resolved.Scope, nil
}
