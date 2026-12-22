package repository

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// effectiveRoleRows reads the user's assignments in effect: with a tenant,
// its own and the ones of no tenant, so platform_admin still works
// cross-tenant; with a company too, that company's and the ones covering every
// company.
func (r *postgresUserRepository) effectiveRoleRows(
	ctx context.Context,
	q db.DBTX,
	userID, tenantID, companyID string,
) ([]map[string]any, error) {
	scopeClause := ""
	args := []any{userID}
	if tenantID != "" {
		args = append(args, tenantID)
		scopeClause = " AND (ur.tenant_id = $2 OR ur.tenant_id IS NULL)"
		if companyID != "" {
			args = append(args, companyID)
			scopeClause += " AND (ur.company_id = $3 OR ur.company_id IS NULL)"
		}
	}
	rows, err := q.Query(ctx, `
		SELECT COALESCE(ur.role_type, '') AS role_type,
		       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
		       COALESCE(ur.company_id::text, '') AS company_id,
		       COALESCE(ur.role_id::text, '') AS role_id,
		       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id,
		       COALESCE(ur.is_default, false) AS is_default,
		       COALESCE(ur.id::text, '') AS assignment_id,
		       COALESCE(r.name, '') AS role_name,
		       ur.warehouse_ids
		FROM user_roles ur
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE ur.auth_user_id = $1
		  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+scopeClause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var roleType, baseRoleType, rowCompanyID, roleID, rowTenantID, assignmentID, roleName string
		var isDefault bool
		var warehouseIDs []string
		if err := rows.Scan(
			&roleType, &baseRoleType, &rowCompanyID, &roleID, &rowTenantID, &isDefault, &assignmentID, &roleName, &warehouseIDs,
		); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{
			"id": assignmentID, "role_type": roleType, "base_role_type": baseRoleType,
			"company_id": rowCompanyID, "role_id": roleID, "tenant_id": rowTenantID,
			"is_default": isDefault, "is_active": true, "status": "active", "role_name": roleName, "warehouse_ids": warehouseIDs,
		})
	}
	return items, rows.Err()
}

// GetEffectiveRoleForUser is the strongest of GetEffectiveRolesForUser, or ""
// for a user without a role.
func (r *postgresUserRepository) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	roles, err := r.GetEffectiveRolesForUser(ctx, userID)
	if err != nil || len(roles) == 0 {
		return "", err
	}
	return roles[0], nil
}

// GetEffectiveRolesForUser returns the types of the roles the user holds in
// the scope's company, strongest first. It avoids replica routing so auth
// requests see recent role revocations.
func (r *postgresUserRepository) GetEffectiveRolesForUser(ctx context.Context, userID string) ([]string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, apperr.BadRequest("user_id is required")
	}
	scope := tenant.FromContext(ctx)
	items, err := r.effectiveRoleRows(ctx, r.querier(ctx), userID, scope.TenantID, strings.TrimSpace(scope.CompanyID))
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_user_roles_failed", "get_user_roles", fmt.Errorf("get user roles: %w", err))
	}
	var roles []string
	for _, g := range ResolveRoleIdentity(EffectiveUserRoles(items, scope, time.Now().UTC())).Grants() {
		roles = append(roles, g.Role)
	}
	return roles, nil
}

// GetResolvedRoleIdentity returns the roles the user holds in the scope's
// company (or the one a sign-in lands in): the highest-privilege one, with its
// base_role_type and role_id for enriched JWT claims, and the others.
func (r *postgresUserRepository) GetResolvedRoleIdentity(
	ctx context.Context,
	userID string,
) (*ResolvedRoleIdentity, error) {
	scope := tenant.FromContext(ctx)
	items, err := r.effectiveRoleRows(ctx, r.readQuerier(ctx), userID, scope.TenantID, strings.TrimSpace(scope.CompanyID))
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_resolved_role_identity_failed", "get_resolved_role_identity", fmt.Errorf("get resolved role identity: %w", err))
	}
	return ResolveRoleIdentity(EffectiveUserRoles(items, scope, time.Now().UTC())), nil
}

// GetRoleForCompany returns the roles a user acts under in one company, by the
// same rule as GetResolvedRoleIdentity, or nil when the user holds none of
// that company's own.
func (r *postgresUserRepository) GetRoleForCompany(
	ctx context.Context,
	userID, companyID string,
) (*ResolvedRoleIdentity, error) {
	uid := strings.TrimSpace(userID)
	cid := strings.TrimSpace(companyID)
	if uid == "" || cid == "" {
		return nil, nil
	}
	all, err := r.effectiveRoleRows(ctx, r.readQuerier(ctx), uid, "", "")
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_role_for_company_failed", "get_role_for_company", fmt.Errorf("get role for company: %w", err))
	}
	tenantID := ""
	for _, row := range all {
		if row["company_id"] == cid {
			tenantID = conv.AsString(row["tenant_id"])
		}
	}
	if tenantID == "" {
		return nil, nil
	}
	items := slices.DeleteFunc(all, func(row map[string]any) bool { return row["tenant_id"] != tenantID })
	return ResolveRoleIdentity(EffectiveUserRoles(items, tenant.Scope{TenantID: tenantID, CompanyID: cid}, time.Now().UTC())), nil
}

// GetRolesForCompany returns every role a user acts under in one company of
// the caller's workspace, strongest first, with its name and the branches it
// covers. The roles covering every company are among them.
func (r *postgresUserRepository) GetRolesForCompany(ctx context.Context, userID, companyID string) ([]plugincaps.CompanyRole, error) {
	uid := strings.TrimSpace(userID)
	scope := tenant.Scope{TenantID: strings.TrimSpace(tenant.FromContext(ctx).TenantID), CompanyID: strings.TrimSpace(companyID)}
	if uid == "" || scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil
	}
	items, err := r.effectiveRoleRows(ctx, r.readQuerier(ctx), uid, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_roles_for_company_failed", "get_roles_for_company", fmt.Errorf("get roles for company: %w", err))
	}
	rows, _ := EffectiveUserRoles(items, scope, time.Now().UTC())
	var roles []plugincaps.CompanyRole
	for _, row := range rows {
		if conv.AsString(row["tenant_id"]) != scope.TenantID {
			continue
		}
		roles = append(roles, plugincaps.CompanyRole{
			RoleType: assignmentRole(row), RoleID: conv.AsString(row["role_id"]),
			RoleName: strings.TrimSpace(conv.AsString(row["role_name"])), WarehouseIDs: conv.AsStringList(row["warehouse_ids"]),
		})
	}
	return roles, nil
}

// UserHasActiveRoleForCompany reports whether the user has an active role assignment for the given company.
func (r *postgresUserRepository) UserHasActiveRoleForCompany(ctx context.Context, userID, companyID string) (bool, error) {
	uid := strings.TrimSpace(userID)
	cid := strings.TrimSpace(companyID)
	if uid == "" || cid == "" {
		return false, nil
	}
	var exists bool
	err := r.readQuerier(ctx).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_roles ur
			WHERE ur.auth_user_id = $1
			  AND ur.company_id = $2
			  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
		)
	`, uid, cid).Scan(&exists)
	if err != nil {
		return false, logUserRepoError(ctx, "auth.user_repo.user_roles_lookup_for_company_failed", "user_roles_lookup_for_company", fmt.Errorf("user_roles lookup for company: %w", err))
	}
	return exists, nil
}

// GetCompanyTenantID returns the tenant_id of a company by its ID.
// Used by switch-company to verify the target company belongs to the caller's tenant.
