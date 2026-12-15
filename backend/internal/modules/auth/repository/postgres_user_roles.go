package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetEffectiveRoleForUser avoids replica routing so auth requests see recent role revocations.
func (r *postgresUserRepository) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	var err error
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "", apperr.BadRequest("user_id is required")
	}
	scope := tenant.FromContext(ctx)
	tenantID := scope.TenantID
	companyID := strings.TrimSpace(scope.CompanyID)

	var (
		rows pgx.Rows
	)
	if tenantID != "" {
		// Prefer roles scoped to the caller's tenant; fall back to global roles
		// (tenant_id IS NULL) so platform_admin still works cross-tenant.
		companyClause := ""
		args := []any{userID, tenantID}
		if companyID != "" {
			companyClause = " AND (ur.company_id = $3 OR ur.company_id IS NULL)"
			args = append(args, companyID)
		}
		rows, err = r.querier(ctx).Query(ctx, `
			SELECT COALESCE(ur.role_type, r.base_role_type, '') AS role_type,
			       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
			       COALESCE(ur.company_id::text, '') AS company_id,
			       COALESCE(ur.role_id::text, '') AS role_id,
			       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id,
			       COALESCE(ur.is_default, false) AS is_default,
			       COALESCE(ur.id::text, '') AS assignment_id
			FROM user_roles ur
			LEFT JOIN roles r ON r.id = ur.role_id
			WHERE ur.auth_user_id = $1
			  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
			  AND (ur.tenant_id = $2 OR ur.tenant_id IS NULL)
			  `+companyClause, args...)
	} else {
		rows, err = r.querier(ctx).Query(ctx, `
			SELECT COALESCE(ur.role_type, r.base_role_type, '') AS role_type,
			       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
			       COALESCE(ur.company_id::text, '') AS company_id,
			       COALESCE(ur.role_id::text, '') AS role_id,
			       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id,
			       COALESCE(ur.is_default, false) AS is_default,
			       COALESCE(ur.id::text, '') AS assignment_id
			FROM user_roles ur
			LEFT JOIN roles r ON r.id = ur.role_id
			WHERE ur.auth_user_id = $1
			  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
		`, userID)
	}
	if err != nil {
		return "", logUserRepoError(ctx, "auth.user_repo.get_user_roles_failed", "get_user_roles", fmt.Errorf("get user roles: %w", err))
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var roleType, baseRoleType, rowCompanyID, roleID, rowTenantID, assignmentID string
		var isDefault bool
		if err := rows.Scan(
			&roleType, &baseRoleType, &rowCompanyID, &roleID, &rowTenantID, &isDefault, &assignmentID,
		); err != nil {
			return "", err
		}
		items = append(items, map[string]any{
			"id": assignmentID, "role_type": roleType, "base_role_type": baseRoleType,
			"company_id": rowCompanyID, "role_id": roleID, "tenant_id": rowTenantID,
			"is_default": isDefault, "is_active": true, "status": "active",
		})
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	best, _ := SelectEffectiveUserRole(items, scope, time.Now().UTC())
	if best != nil {
		roleType := strings.TrimSpace(conv.AsString(best["role_type"]))
		if roleType == "" {
			roleType = strings.TrimSpace(conv.AsString(best["base_role_type"]))
		}
		return tenant.NormalizeRoleForScope(roleType, conv.AsString(best["tenant_id"])), nil
	}
	return "", nil
}

// GetResolvedRoleIdentity returns the highest-privilege role identity for the user,
// including base_role_type, company_id, and role_id for enriched JWT claims.
func (r *postgresUserRepository) GetResolvedRoleIdentity(
	ctx context.Context,
	userID string,
) (*ResolvedRoleIdentity, error) {
	scope := tenant.FromContext(ctx)
	tenantID := scope.TenantID
	companyID := strings.TrimSpace(scope.CompanyID)

	var (
		rows pgx.Rows
		err  error
	)
	if tenantID != "" {
		companyClause := ""
		args := []any{userID, tenantID}
		if companyID != "" {
			companyClause = " AND (ur.company_id = $3 OR ur.company_id IS NULL)"
			args = append(args, companyID)
		}
		rows, err = r.readQuerier(ctx).Query(ctx, `
			SELECT COALESCE(ur.role_type, '') AS role_type,
			       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
			       COALESCE(ur.company_id::text, '') AS company_id,
			       COALESCE(ur.role_id::text, '') AS role_id,
			       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id,
			       COALESCE(ur.is_default, false) AS is_default,
			       COALESCE(ur.id::text, '') AS assignment_id
			FROM user_roles ur
			LEFT JOIN roles r ON r.id = ur.role_id
			WHERE ur.auth_user_id = $1
			  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
			  AND (ur.tenant_id = $2 OR ur.tenant_id IS NULL)
			  `+companyClause, args...)
	} else {
		rows, err = r.readQuerier(ctx).Query(ctx, `
			SELECT COALESCE(ur.role_type, '') AS role_type,
			       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
			       COALESCE(ur.company_id::text, '') AS company_id,
			       COALESCE(ur.role_id::text, '') AS role_id,
			       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id,
			       COALESCE(ur.is_default, false) AS is_default,
			       COALESCE(ur.id::text, '') AS assignment_id
			FROM user_roles ur
			LEFT JOIN roles r ON r.id = ur.role_id
			WHERE ur.auth_user_id = $1
			  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
		`, userID)
	}
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_resolved_role_identity_failed", "get_resolved_role_identity", fmt.Errorf("get resolved role identity: %w", err))
	}
	defer rows.Close()

	items := []map[string]any{}
	for rows.Next() {
		var roleType, baseRoleType, rowCompanyID, roleID, rowTenantID, assignmentID string
		var isDefault bool
		if err := rows.Scan(
			&roleType, &baseRoleType, &rowCompanyID, &roleID, &rowTenantID, &isDefault, &assignmentID,
		); err != nil {
			return nil, err
		}
		items = append(items, map[string]any{
			"id": assignmentID, "role_type": roleType, "base_role_type": baseRoleType,
			"company_id": rowCompanyID, "role_id": roleID, "tenant_id": rowTenantID,
			"is_default": isDefault, "is_active": true, "status": "active",
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	best, selectedCompanyID := SelectEffectiveUserRole(items, scope, time.Now().UTC())
	if best == nil {
		return nil, nil
	}
	roleType := strings.TrimSpace(conv.AsString(best["role_type"]))
	if roleType == "" {
		roleType = strings.TrimSpace(conv.AsString(best["base_role_type"]))
	}
	return &ResolvedRoleIdentity{
		RoleType:     tenant.NormalizeRoleForScope(roleType, conv.AsString(best["tenant_id"])),
		BaseRoleType: strings.TrimSpace(conv.AsString(best["base_role_type"])),
		CompanyID:    selectedCompanyID,
		RoleID:       strings.TrimSpace(conv.AsString(best["role_id"])),
	}, nil
}

// GetRoleForCompany returns the role identity for a specific user + company combination.
func (r *postgresUserRepository) GetRoleForCompany(
	ctx context.Context,
	userID, companyID string,
) (*ResolvedRoleIdentity, error) {
	uid := strings.TrimSpace(userID)
	cid := strings.TrimSpace(companyID)
	if uid == "" || cid == "" {
		return nil, nil
	}
	rows, err := r.readQuerier(ctx).Query(ctx, `
		SELECT COALESCE(ur.role_type, '') AS role_type,
		       COALESCE(ur.base_role_type, COALESCE(r.base_role_type, '')) AS base_role_type,
		       COALESCE(ur.role_id::text, '') AS role_id,
		       COALESCE(ur.tenant_id::text, '') AS role_row_tenant_id
		FROM user_roles ur
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE ur.auth_user_id = $1
		  AND ur.company_id = $2
		  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
	`, uid, cid)
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_role_for_company_failed", "get_role_for_company", fmt.Errorf("get role for company: %w", err))
	}
	defer rows.Close()

	// A user can hold more than one active role row for the same company. Select
	// the highest-privilege one deterministically (same ranking as
	// GetResolvedRoleIdentity) so the role minted into SwitchCompany token claims
	// is stable, not whichever row Postgres returned first. Custom/unrankable
	// rows fall back to the first row so they still resolve.
	var best, fallback *ResolvedRoleIdentity
	bestLevel := 999
	for rows.Next() {
		var roleType, baseRoleType, roleID, rowTenantID string
		if err := rows.Scan(&roleType, &baseRoleType, &roleID, &rowTenantID); err != nil {
			return nil, err
		}
		roleType = strings.ToLower(strings.TrimSpace(roleType))
		identity := &ResolvedRoleIdentity{
			RoleType:     roleType,
			BaseRoleType: strings.TrimSpace(baseRoleType),
			CompanyID:    cid,
			RoleID:       strings.TrimSpace(roleID),
		}
		if fallback == nil {
			fallback = identity
		}
		if roleType == "" {
			continue
		}
		normalized := tenant.NormalizeRoleForScope(roleType, rowTenantID)
		if lvl, ok := roleLevelForResolver[normalized]; ok && lvl < bestLevel {
			bestLevel = lvl
			identity.RoleType = normalized
			best = identity
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if best != nil {
		return best, nil
	}
	return fallback, nil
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
