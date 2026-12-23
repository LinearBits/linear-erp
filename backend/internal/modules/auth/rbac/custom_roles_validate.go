package rbac

import (
	"context"
	"fmt"
	"maps"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func assertCustomRoleInScope(role map[string]any, resolved tenant.ResolvedScope) error {
	if role == nil {
		return apperr.NotFound("role", "")
	}
	roleID := conv.AsString(role["id"])
	roleTenant := strings.TrimSpace(conv.AsString(role["tenant_id"]))
	// An archived role is a deleted one: deleteCustomRole archives it.
	if roleTenant == "" || roleTenant != strings.TrimSpace(resolved.TenantID) ||
		conv.ToBool(role["is_system_role"]) || conv.ToBool(role["is_system"]) || conv.ToBool(role["archived"]) {
		return apperr.NotFound("role", roleID)
	}
	if strings.TrimSpace(conv.AsString(role["company_id"])) != strings.TrimSpace(resolved.CompanyID) {
		return apperr.NotFound("role", roleID)
	}
	return nil
}

func validateDelegatedPermissions(ctx context.Context, permissions []authtypes.CustomRolePermissionEntry) error {
	for _, permission := range permissions {
		resource := platformauth.NormalizeResource(permission.Resource)
		action := platformauth.NormalizeAction(permission.Action)
		if resource == "" || action == "" {
			return apperr.Validation("permission resource and action are required")
		}
		if !permission.Granted {
			continue
		}
		if err := platformauth.CheckPermission(ctx, resource, action); err != nil {
			return apperr.Forbidden(fmt.Sprintf("You can't grant %s: %s because your own role doesn't include it.", resource, action))
		}
	}
	return nil
}

// validateAssignerHoldsRoleGrants refuses to assign a custom role that grants
// a permission the caller does not hold. Its base role type passing the
// hierarchy check is not enough: a custom role can grant more than its base
// role, so assigning it would hand those extra permissions on. Nor may it reach
// further than the caller's own roles do (platformauth.RefuseWiderRules).
func (s *Service) validateAssignerHoldsRoleGrants(ctx context.Context, role map[string]any) error {
	if builtInRole(role) {
		return nil
	}
	rows, err := listRolePermissionsPaged(ctx, s.crud, conv.AsString(role["id"]))
	if err != nil {
		return apperr.Internal("list role permissions", err)
	}
	grants := make([]authtypes.CustomRolePermissionEntry, 0, len(rows))
	for _, row := range rows {
		entry := authtypes.CustomRolePermissionEntry{
			Resource: conv.AsString(row["resource"]),
			Action:   conv.AsString(row["action"]),
			Granted:  conv.ToBool(row["granted"]),
		}
		if entry.Granted && strings.TrimSpace(entry.Resource) != "" && strings.TrimSpace(entry.Action) != "" {
			grants = append(grants, entry)
		}
	}
	if err := validateDelegatedPermissions(ctx, grants); err != nil {
		return apperr.Forbidden("cannot assign a role that grants a permission the caller does not hold")
	}
	rules, err := platformauth.RoleRulesOf(role)
	if err != nil {
		return apperr.Internal("read role rules", err)
	}
	return platformauth.RefuseWiderRules(ctx, rules, rolePermissions(conv.AsString(role["base_role_type"]), grants))
}

func validateCustomRoleHierarchy(callerRole, baseRoleType string) error {
	baseRoleType = strings.ToLower(strings.TrimSpace(baseRoleType))
	if baseRoleType == "" || platformauth.AssignmentLevel(baseRoleType) >= 999 {
		return apperr.Validation("base_role_type must be a known role")
	}
	if !rolelevel.CanAssign(strings.ToLower(strings.TrimSpace(callerRole)), baseRoleType) {
		return apperr.Forbidden("caller cannot manage a custom role at or above their privilege level")
	}
	return nil
}

// RequireRoleManageable holds a generic save, archive or restore of a role to
// the rules updateCustomRolePermissions applies: a custom role of the caller's
// company, below the caller's own rank. Its data scope and field permissions
// widen what the role's holders see as much as its grants do. The workspace
// owner, a platform admin and the server itself (no user) are not held.
func RequireRoleManageable(ctx context.Context, role map[string]any) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role) {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	if role != nil {
		// Archive and restore are checked on the row they wrote.
		role = maps.Clone(role)
		delete(role, "archived")
	}
	if err := assertCustomRoleInScope(role, resolved); err != nil {
		return err
	}
	return validateCustomRoleHierarchy(
		platformauth.AuthorityRole(ctx, "role", platformauth.ActionEdit, platformauth.ActionDelete), conv.AsString(role["base_role_type"]),
	)
}
