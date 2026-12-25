package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
)

// DeleteIdentity deletes the account u within the caller's tenant, which frees
// its email. Role assignments, tokens, preferences and MFA steps go with the
// users row (ON DELETE CASCADE); here go the tracked sessions and the tenant's
// invitations for the email. The POS PIN and badge on the linked employee are
// HR's (users.Service.DeleteUser clears them first, through hr.accounts).
// History that names the user (sales, audit, the employee record) keeps its
// row with the reference cleared (ON DELETE SET NULL).
func (r *postgresUserRepository) DeleteIdentity(ctx context.Context, u *types.User) error {
	q := r.querier(ctx)
	// Each statement names the account's own tenant: a platform operator runs
	// with row security bypassed, and an email can be invited by other
	// workspaces too, whose invitations are not this account's.
	tenantID := strings.TrimSpace(u.TenantID)
	if _, err := q.Exec(ctx, `DELETE FROM user_sessions WHERE raw_payload->>'auth_user_id' = $1
		AND ($2 = '' OR tenant_id = NULLIF($2, '')::uuid)`, u.ID, tenantID); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	if tenantID != "" {
		if _, err := q.Exec(ctx, `DELETE FROM company_invitations WHERE lower(email) = lower($1) AND tenant_id = $2::uuid`, u.Email, tenantID); err != nil {
			return fmt.Errorf("delete user invitations: %w", err)
		}
	}
	args, where := userUpdateScope(ctx, u, []any{u.ID})
	tag, err := q.Exec(ctx, `DELETE FROM workspace_members WHERE `+where, args...)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return types.ErrUserNotFound
	}
	return nil
}

// HasOtherActiveAdmin reports whether an active account other than userID
// holds a tenant or company admin role in tenantID. With tenantWide only a
// workspace-wide grant (tenant_admin, owner or admin, on no company) counts:
// a company admin cannot stand in for the workspace's last administrator.
func (r *postgresUserRepository) HasOtherActiveAdmin(ctx context.Context, tenantID, userID string, tenantWide bool) (bool, error) {
	var exists bool
	err := r.querier(ctx).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_roles ur
			JOIN workspace_members u ON u.id = ur.member_id
			WHERE ur.tenant_id = $1::uuid AND ur.member_id <> $2
			  AND (LOWER(ur.role_type) IN ('tenant_admin', 'owner', 'admin', 'company_admin')
			    OR LOWER(COALESCE(ur.base_role_type, '')) IN ('tenant_admin', 'owner', 'admin', 'company_admin'))
			  AND (NOT $3 OR (
			        NULLIF(BTRIM(COALESCE(ur.company_id, '')), '') IS NULL
			    AND (LOWER(ur.role_type) IN ('tenant_admin', 'owner', 'admin')
			      OR LOWER(COALESCE(ur.base_role_type, '')) IN ('tenant_admin', 'owner', 'admin'))))
			  AND `+identity.UsableAccountSQL("u")+`
			  AND u.deleted_at IS NULL
			  AND `+effectiveUserRolePredicate+`
		)`, tenantID, userID, tenantWide).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("look up other admins: %w", err)
	}
	return exists, nil
}
