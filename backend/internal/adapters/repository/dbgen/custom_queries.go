package dbgen

import (
	"context"
)

// CheckUserCompanyAccess verifies if a specific user has access to a company
// via the user_roles table and tenant boundary.
func (q *Queries) CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error) {
	var exists bool
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM companies c
			WHERE c.id = $2
			  AND c.tenant_id = $3
			  AND (
				-- 1. Check direct company access or tenant-level administrative access,
				--    only while the company is open: an archived, switched-off or
				--    deleted company takes no requests from its members.
				(c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
				AND EXISTS (
					SELECT 1
					FROM user_roles ur
					LEFT JOIN roles r ON r.id = ur.role_id
					WHERE ur.auth_user_id = $1
					  AND COALESCE(ur.is_active, true) = true
					  AND ur.deleted_at IS NULL
					  AND (ur.status IS NULL OR trim(ur.status) = '' OR lower(trim(ur.status)) = 'active')
					  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
					  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
					  AND (
						-- Direct match for the company
						ur.company_id = $2
						-- Or an effective tenant-administrator assignment for this tenant.
						OR (
							ur.company_id IS NULL
							AND ur.tenant_id = c.tenant_id
							AND lower(trim(coalesce(nullif(trim(ur.role_type), ''), r.base_role_type, '')))
								IN ('tenant_admin', 'owner', 'admin')
						)
					  )
				))
				-- 2. Cross-tenant platform admins bypass everything
				OR EXISTS (
					SELECT 1
					FROM user_roles ur
					LEFT JOIN roles r ON r.id = ur.role_id
					WHERE ur.auth_user_id = $1
					  AND COALESCE(ur.is_active, true) = true
					  AND ur.deleted_at IS NULL
					  AND (ur.status IS NULL OR trim(ur.status) = '' OR lower(trim(ur.status)) = 'active')
					  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
					  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
					  AND ur.company_id IS NULL
					  AND ur.tenant_id IS NULL
					  AND lower(trim(coalesce(nullif(trim(ur.role_type), ''), r.base_role_type, ''))) = 'platform_admin'
				)
			  )
		)`
	err := q.db.QueryRow(ctx, query, userID, companyID, tenantID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// CheckUserTenantAccess verifies the user has an active role assignment in the tenant.
func (q *Queries) CheckUserTenantAccess(ctx context.Context, userID, tenantID string) (bool, error) {
	var exists bool
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM user_roles ur
			WHERE ur.auth_user_id = $1
			  AND ur.tenant_id = $2
			  AND COALESCE(ur.is_active, true) = true
			  AND ur.deleted_at IS NULL
			  AND (ur.status IS NULL OR trim(ur.status) = '' OR lower(trim(ur.status)) = 'active')
			  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
			  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())
		)`
	err := q.db.QueryRow(ctx, query, userID, tenantID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}
