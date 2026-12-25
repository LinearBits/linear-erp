package erp

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// linkProfile links an account an administrator made to the LinearBits member
// who has just opened it under its verified email. ERP notifications, learning
// and certifications reach a person through that link, and only an accepted
// invitation set it. A failure leaves the account found by email, as before.
func (r *Runtime) linkProfile(ctx context.Context, userID, profileID, email string) {
	padProfile := nullableUUID(profileID)
	if padProfile == nil {
		return
	}
	err := r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(txCtx, `
			UPDATE workspace_members u SET user_id = $2::uuid, updated_at = now()
			 WHERE u.id = $1 AND u.user_id IS NULL AND u.deleted_at IS NULL AND lower(u.email) = $3
			   AND NOT EXISTS (SELECT 1 FROM workspace_members o
			                    WHERE o.user_id = $2::uuid AND o.deleted_at IS NULL
			                      AND o.tenant_id IS NOT DISTINCT FROM u.tenant_id)`,
			userID, padProfile, email)
		return err
	})
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.link_profile_failed", "erp.Runtime.linkProfile", "update_users", err)
	}
}
