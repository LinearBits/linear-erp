package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (r *postgresUserRepository) GetCompanyAccess(ctx context.Context, userID string) ([]types.UserCompanyAccess, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	const q = `
		SELECT
			'7e7b15ff-0167-5b1b-9a40-6be6b44c8cba' || ur.id::text as id,
			$1::text as user_id,
			ur.company_id::text as company_id,
			ur.role_id::text as role_id,
			COALESCE(ur.role_type, COALESCE(r.base_role_type, '')) AS role_type,
			COALESCE(ur.is_default, false) AS is_default,
			ur.created_at
		FROM user_roles ur
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE ur.member_id::text = $1
			AND ` + effectiveUserRolePredicate + openCompanyRolePredicate + `
			AND ur.company_id IS NOT NULL
		ORDER BY ur.company_id
	`

	rows, err := r.readQuerier(ctx).Query(ctx, q, userID)
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_company_access_failed", "get_company_access", fmt.Errorf("get company access: %w", err))
	}
	defer rows.Close()

	var access []types.UserCompanyAccess
	for rows.Next() {
		var a types.UserCompanyAccess
		var roleID *string
		var roleType *string
		var createdAt *time.Time
		if err := rows.Scan(&a.ID, &a.UserID, &a.CompanyID, &roleID, &roleType, &a.IsDefault, &createdAt); err != nil {
			return nil, logUserRepoError(ctx, "auth.user_repo.scan_company_access_row_failed", "scan_company_access_row", fmt.Errorf("scan company access row: %w", err))
		}
		if roleID != nil {
			a.RoleID = *roleID
		}
		if roleType != nil {
			a.RoleType = *roleType
		}
		if createdAt != nil {
			a.CreatedAt = *createdAt
		} else {
			a.CreatedAt = time.Now()
		}
		access = append(access, a)
	}
	return access, rows.Err()
}

func (r *postgresUserRepository) AddCompanyAccess(ctx context.Context, a *types.UserCompanyAccess) error {
	roleType := strings.TrimSpace(a.RoleType)
	roleID := strings.TrimSpace(a.RoleID)
	// Invitation and provisioning paths pass a role rank slug, not a roles.id FK.
	if roleType == "" && roleID != "" {
		roleType = roleID
		roleID = ""
	}
	if tenant.IsTenantAdminRole(roleType) {
		roleType = "company_admin"
		roleID = ""
	}
	// The role is added to the ones the user has. A conflict is the same role
	// under a lapsed or scheduled assignment, which is given again whole.
	const q = `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_id, role_type, base_role_type, is_active, status, created_at, warehouse_ids, is_default)
		VALUES (
			$1, $2,
			(SELECT tenant_id FROM companies WHERE id = $3),
			$3,
			CASE WHEN $4 <> '' THEN $4 ELSE NULL END,
			NULLIF($5, ''),
			NULLIF($5, ''),
			true,
			'active',
			$6,
			$7,
			NOT EXISTS (SELECT 1 FROM user_roles held
				WHERE held.member_id = $2 AND held.is_default AND held.deleted_at IS NULL
				  AND held.tenant_id = (SELECT tenant_id FROM companies WHERE id = $3))
		)
		ON CONFLICT (member_id, tenant_id, company_id, (COALESCE(NULLIF(role_id, ''), lower(role_type))))
		WHERE member_id IS NOT NULL
		  AND deleted_at IS NULL
		  AND COALESCE(is_active, true) = true
		DO UPDATE SET
			role_id = EXCLUDED.role_id,
			role_type = COALESCE(NULLIF(EXCLUDED.role_type, ''), user_roles.role_type),
			base_role_type = COALESCE(NULLIF(EXCLUDED.base_role_type, ''), user_roles.base_role_type),
			warehouse_ids = EXCLUDED.warehouse_ids,
			is_active = true,
			status = 'active',
			valid_from = NULL,
			expires_at = NULL,
			updated_at = NOW()
		RETURNING row_to_json(user_roles.*)`

	a.CreatedAt = time.Now()
	branches := a.WarehouseIDs
	if branches == nil {
		branches = []string{}
	}
	var role map[string]any
	err := r.querier(ctx).QueryRow(ctx, q, a.ID, a.UserID, a.CompanyID, roleID, roleType, a.CreatedAt, branches).Scan(&role)
	if err != nil {
		return logUserRepoError(ctx, "auth.user_repo.add_company_access_failed", "add_company_access", fmt.Errorf("add company access: %w", err))
	}
	return crud.PublishCreated(tenant.WithRowScope(ctx, role), "UserRole", conv.AsString(role["id"]), role)
}

// GetUserCompaniesForJWT returns the open companies the user can work in, with
// the role held there: each company the user has a role in, and for a
// tenant-wide administrator every open company of the tenant (including those
// someone else created), so the switcher and the single-company landing see
// them. A company with roles of its own is listed once, with the strongest.
func (r *postgresUserRepository) GetUserCompaniesForJWT(ctx context.Context, userID string) ([]claims.CompanyClaim, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	const tenantWideRole = `lower(btrim(COALESCE(NULLIF(btrim(ur.role_type), ''), r.base_role_type, '')))`
	const q = `
		SELECT c.id, c.name, c.tenant_id,
		       COALESCE(ur.role_type, COALESCE(r.base_role_type, '')) AS role, 0 AS via_tenant
		FROM user_roles ur
		JOIN companies c ON c.id = ur.company_id AND (ur.tenant_id IS NULL OR ur.tenant_id = c.tenant_id)
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE ur.member_id::text = $1
		  AND ` + effectiveUserRolePredicate + `
		  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
		  AND ur.company_id IS NOT NULL
		UNION
		SELECT c.id, c.name, c.tenant_id, ` + tenantWideRole + ` AS role, 1 AS via_tenant
		FROM user_roles ur
		JOIN companies c ON c.tenant_id = ur.tenant_id
		LEFT JOIN roles r ON r.id = ur.role_id
		WHERE ur.member_id::text = $1
		  AND ` + effectiveUserRolePredicate + `
		  AND ur.company_id IS NULL AND ur.tenant_id IS NOT NULL
		  AND ` + tenantWideRole + ` IN ('tenant_admin', 'owner', 'admin')
		  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
		ORDER BY 2, 1, 5
	`

	rows, err := r.readQuerier(ctx).Query(ctx, q, userID)
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.get_user_companies_jwt_failed", "get_user_companies_jwt", fmt.Errorf("get user companies for jwt: %w", err))
	}
	defer rows.Close()

	var out []claims.CompanyClaim
	seen := map[string]int{}
	viaTenantWide := map[string]int{}
	for rows.Next() {
		var cc claims.CompanyClaim
		var viaTenant int
		if err := rows.Scan(&cc.ID, &cc.Name, &cc.TenantID, &cc.Role, &viaTenant); err != nil {
			return nil, logUserRepoError(ctx, "auth.user_repo.scan_company_claim_row_failed", "scan_company_claim_row", fmt.Errorf("scan company claim row: %w", err))
		}
		// Rows come by name, id, then company roles before tenant-wide ones.
		at, listed := seen[cc.ID]
		if !listed {
			seen[cc.ID], viaTenantWide[cc.ID] = len(out), viaTenant
			out = append(out, cc)
			continue
		}
		if viaTenant == viaTenantWide[cc.ID] && platformauth.ResolverLevel(cc.Role) < platformauth.ResolverLevel(out[at].Role) {
			out[at].Role = cc.Role
		}
	}
	return out, rows.Err()
}
