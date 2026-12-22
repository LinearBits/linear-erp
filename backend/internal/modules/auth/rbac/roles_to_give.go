package rbac

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CheckRolesToGive refuses roles the caller may not give a person in
// companyID, and returns the rest named, strongest first and each once. The
// rules are the ones an assignment is held to: a company role below the
// caller's own rank, granting nothing the caller does not hold, for branches
// the caller's own role reaches.
func (s *Service) CheckRolesToGive(ctx context.Context, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	if len(roles) == 0 {
		return nil, apperr.Validation("choose at least one role").WithDetails(map[string]any{"field": "roles"})
	}
	if len(roles) > maxRolesPerCompany {
		return nil, apperr.Validation("a person can have at most 10 roles in one company").
			WithDetails(map[string]any{"field": "roles"})
	}
	scope := tenant.FromContext(ctx)
	caller := access.GrantingRole(ctx)
	out := make([]plugincaps.CompanyRole, 0, len(roles))
	seen := map[string]bool{}
	for _, given := range roles {
		roleType := strings.ToLower(strings.TrimSpace(given.RoleType))
		if roleType == "" {
			return nil, apperr.Validation("role is required").WithDetails(map[string]any{"field": "roles"})
		}
		if rolelevel.AssignmentLevel(roleType) >= 999 || tenant.IsTenantAdminRole(roleType) || tenant.IsPlatformAdminRole(roleType) ||
			roleType == "setup_admin" || roleType == "customer" {
			return nil, apperr.Validation("role must be a company role").WithDetails(map[string]any{"field": "roles"})
		}
		if !rolelevel.CanAssign(caller, roleType) {
			return nil, apperr.Forbidden("you cannot give a role at or above your own")
		}
		role, err := s.assignableRole(ctx, strings.TrimSpace(given.RoleID), roleType, scope.TenantID, companyID)
		if err != nil {
			return nil, err
		}
		branches, err := s.assignableBranches(ctx, given.WarehouseIDs, roleType, scope.TenantID, companyID)
		if err != nil {
			return nil, err
		}
		if err := role.requireBranches(branches); err != nil {
			return nil, err
		}
		if err := refuseWiderBranches(ctx, branches); err != nil {
			return nil, err
		}
		stored := plugincaps.CompanyRole{RoleType: roleType, WarehouseIDs: branches}
		key := roleType
		if role.custom {
			stored.RoleID, stored.RoleName, key = role.roleID, role.name, role.roleID
		}
		if seen[key] {
			return nil, apperr.Validation("choose each role once").WithDetails(map[string]any{"field": "roles"})
		}
		seen[key] = true
		out = append(out, stored)
	}
	slices.SortStableFunc(out, func(a, b plugincaps.CompanyRole) int {
		return platformauth.ResolverLevel(a.RoleType) - platformauth.ResolverLevel(b.RoleType)
	})
	return out, nil
}
