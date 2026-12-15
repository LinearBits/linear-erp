package approval

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NonceChecker is implemented by nonce stores that can report whether a nonce
// was already claimed without claiming it. Consume uses it as a pre-check when
// the claim itself is made inside a database transaction.
type NonceChecker interface {
	Used(ctx context.Context, nonce string) (bool, error)
}

// claimNonceTx records the token's nonce in approval_token_nonces inside the
// caller's transaction. It returns false when the nonce is already recorded
// (by a committed transaction, or by a concurrent one that then commits). The
// claim commits or rolls back with the operation it authorizes. Each claim
// also prunes a bounded batch of long-expired rows visible to the tenant.
func claimNonceTx(ctx context.Context, tx pgx.Tx, c Claims, tenantID, companyID string, expiresAt time.Time) (bool, error) {
	tag, err := tx.Exec(ctx,
		`WITH pruned AS (
		   DELETE FROM approval_token_nonces
		   WHERE nonce IN (
		     SELECT nonce FROM approval_token_nonces
		     WHERE expires_at < now() - interval '1 hour'
		     LIMIT 100
		     FOR UPDATE SKIP LOCKED
		   )
		 )
		 INSERT INTO approval_token_nonces
		   (nonce, tenant_id, company_id, action, resource_id, approver_user_id, consumed_by, expires_at)
		 VALUES ($1, NULLIF($2::text, '')::uuid, NULLIF($3::text, ''), $4, $5, $6, NULLIF($7::text, ''), $8)
		 ON CONFLICT (nonce) DO NOTHING`,
		c.Nonce, strings.TrimSpace(tenantID), strings.TrimSpace(companyID), c.Action, c.ResourceID,
		c.ApproverUserID, strings.TrimSpace(tenant.FromContext(ctx).UserID), expiresAt.UTC(),
	)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNonceClaim, err)
	}
	return tag.RowsAffected() == 1, nil
}

// nonceAlreadyUsed is the read-only pre-check against the shared store. It
// catches tokens spent through the store (no-transaction consumers, replicas
// that predate the table). The database claim is authoritative, so a store
// error is logged and ignored rather than failing the operation.
func nonceAlreadyUsed(ctx context.Context, store NonceStore, nonce string) bool {
	checker, ok := store.(NonceChecker)
	if !ok {
		return false
	}
	used, err := checker.Used(ctx, nonce)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "approval.nonce_precheck_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "approval.nonceAlreadyUsed"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return false
	}
	return used
}
