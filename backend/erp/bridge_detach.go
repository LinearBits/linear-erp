package erp

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// detachPadProfileSQL shuts and unlinks the LinearBits member accounts of a
// closed LinearBits account: those linked to its profile ($1), or held under
// its verified email ($2). Business records they wrote stay as they are.
const detachPadProfileSQL = `
	UPDATE users
	   SET status = 'deactivated',
	       pad_profile_id = NULL,
	       updated_at = $3
	 WHERE deleted_at IS NULL
	   AND linearbits_member
	   AND (
	       ($1::uuid IS NOT NULL AND pad_profile_id = $1::uuid)
	       OR ($2 <> '' AND lower(email) = $2)
	   )
	 RETURNING id::text`

type detachQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// DetachPadProfile shuts the ERP accounts a LinearBits account signed in to,
// for its erasure: every LinearBits member account linked to profileID or
// held under email (pass the verified email only) is deactivated and
// unlinked, and their cached sessions and active WebSockets are dropped.
// ERP ledgers are untouched.
func (r *Runtime) DetachPadProfile(ctx context.Context, profileID, email string) error {
	if r == nil {
		return nil
	}
	normalized := normalizeEmail(email)
	padProfile := nullableUUID(profileID)
	if padProfile == nil && normalized == "" {
		return nil
	}
	var detachedUserIDs []string
	var err error
	if r.app != nil && r.app.PrimaryDB() != nil {
		err = r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
			var txErr error
			detachedUserIDs, txErr = detachPadProfileAccounts(txCtx, tx, padProfile, normalized, time.Now().UTC())
			return txErr
		})
	}
	// Dropped after the accounts are shut, so none is cached again from the
	// rows as they were. Every entry goes: a linked account may sit under an
	// address the member no longer uses, and closures are rare.
	if r.sessionCache != nil {
		r.sessionCache.forgetAll()
	}
	for _, userID := range detachedUserIDs {
		platformauth.ForgetUserStatus(userID)
		platformauth.DisconnectUserWS(userID)
	}
	return err
}

func detachPadProfileAccounts(ctx context.Context, q detachQuerier, padProfile any, email string, now time.Time) ([]string, error) {
	rows, err := q.Query(ctx, detachPadProfileSQL, padProfile, email, now)
	if err != nil {
		return nil, fmt.Errorf("erp detach pad profile: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("erp detach pad profile scan: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erp detach pad profile rows: %w", err)
	}
	return ids, nil
}
