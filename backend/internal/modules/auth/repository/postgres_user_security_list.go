package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// SecurityListStore spends single-use entries (MFA recovery code hashes) kept
// as a JSON array under one key of a user's security settings.
type SecurityListStore interface {
	// RemoveSecurityListItem removes item from the array under key in the
	// user's security settings for tenantID, in one conditional update that
	// leaves every other key alone. removed is false when the item was not
	// there (already spent, or the list was replaced); remaining counts what
	// is left.
	RemoveSecurityListItem(ctx context.Context, tenantID, userID, key, item string) (remaining int, removed bool, err error)
}

var _ SecurityListStore = (*postgresUserRepository)(nil)

// Two requests spending different codes at once both pass the WHERE on the
// row they read; the second then fails serialization (REPEATABLE READ) and is
// retried against the first one's result, so neither puts the other's code
// back.
const removeSecurityListItemSQL = `UPDATE user_preferences
	SET security_settings = jsonb_set(security_settings, ARRAY[$3::text], (security_settings -> $3::text) - $4::text),
	    updated_at = now()
	WHERE tenant_id = $1 AND user_id = $2 AND deleted_at IS NULL
	  AND jsonb_typeof(security_settings -> $3::text) = 'array'
	  AND (security_settings -> $3::text) @> jsonb_build_array($4::text)
	RETURNING jsonb_array_length(security_settings -> $3::text)`

func (r *postgresUserRepository) RemoveSecurityListItem(ctx context.Context, tenantID, userID, key, item string) (int, bool, error) {
	if tenantID == "" || userID == "" || key == "" || item == "" {
		return 0, false, nil
	}
	remaining, removed := 0, false
	attempt := func() error {
		err := r.querier(ctx).QueryRow(ctx, removeSecurityListItemSQL, tenantID, userID, key, item).Scan(&remaining)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			remaining, removed = 0, false
			return nil
		case err != nil:
			return err
		}
		removed = true
		return nil
	}
	var err error
	if db.TxFromContext(ctx) != nil {
		err = attempt()
	} else {
		err = postgres.RetryOnSerializationFailure(ctx, attempt)
	}
	if err != nil {
		return 0, false, fmt.Errorf("remove security settings item: %w", err)
	}
	return remaining, removed, nil
}
