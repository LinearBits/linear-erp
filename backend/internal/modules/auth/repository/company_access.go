package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CompanyAccessRow is one role in effect in a company, with whom it was given
// to and the branches it covers.
type CompanyAccessRow struct {
	AssignmentID string
	UserID       string
	FullName     string
	Email        string
	// Status is the account's own; Open says it may still sign in.
	Status     string
	Active     *bool
	LastSignIn *time.Time
	Grant      tenant.RoleGrant
	RoleName   string
	EndsAt     *time.Time
}

// CompanyAccess lists the roles in effect in a company, its own and those of
// every company, by person; customers' portal accounts are left out. userID
// limits it to one person.
func CompanyAccess(ctx context.Context, q db.DBTX, tenantID, companyID, userID string) ([]CompanyAccessRow, error) {
	rows, err := q.Query(ctx, companyAccessQuery, tenantID, companyID, userID)
	if err != nil {
		return nil, fmt.Errorf("list who has access: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CompanyAccessRow, error) {
		var r CompanyAccessRow
		err := row.Scan(&r.AssignmentID, &r.UserID, &r.FullName, &r.Email, &r.Status, &r.Active, &r.LastSignIn,
			&r.Grant.Role, &r.Grant.RoleID, &r.Grant.BaseRoleType, &r.Grant.CompanyID, &r.Grant.WarehouseIDs,
			&r.RoleName, &r.EndsAt)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("list who has access: %w", err)
	}
	return out, nil
}

const companyAccessQuery = `
SELECT ur.id, u.id, COALESCE(btrim(u.full_name), ''), COALESCE(btrim(u.email), ''), COALESCE(lower(btrim(u.status)), ''), u.is_active,
  GREATEST(u.last_login_at, u.last_login),
  lower(COALESCE(NULLIF(btrim(ur.role_type), ''), NULLIF(btrim(ur.base_role_type), ''), NULLIF(btrim(r.base_role_type), ''), '')),
  COALESCE(btrim(ur.role_id), ''),
  lower(COALESCE(NULLIF(btrim(ur.base_role_type), ''), NULLIF(btrim(r.base_role_type), ''), '')),
  COALESCE(btrim(ur.company_id), ''), ur.warehouse_ids,
  COALESCE(CASE WHEN NOT COALESCE(r.is_system_role, false) THEN NULLIF(btrim(r.name), '') END, ''),
  ur.expires_at
FROM user_roles ur
JOIN workspace_members u ON u.id = ur.member_id AND u.tenant_id = ur.tenant_id AND u.deleted_at IS NULL
LEFT JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL AND (r.tenant_id = ur.tenant_id OR r.tenant_id IS NULL)
WHERE ur.tenant_id = $1::uuid AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
  AND ($3 = '' OR u.id::text = $3)
  AND lower(COALESCE(NULLIF(btrim(ur.base_role_type), ''), btrim(ur.role_type), '')) NOT IN ('customer', 'platform_admin')
  AND ` + effectiveUserRolePredicate + `
ORDER BY lower(COALESCE(NULLIF(btrim(u.full_name), ''), u.email)), u.id, ur.created_at, ur.id`
