package http

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// postgresIdempotencyStore keeps the records in http_idempotency_keys, for a
// server without Redis: they outlive a restart and every replica sees them.
type postgresIdempotencyStore struct{ db dbpkg.Pool }

// The pool runs at REPEATABLE READ, so a claim that waited for another one of
// the same key ends in a serialization failure: the next attempt sees the row.
const idempotencyClaimAttempts = 5

const claimIdempotencyKeySQL = `
	WITH claimed AS (
		INSERT INTO http_idempotency_keys (key, tenant_id, value, expires_at)
		VALUES ($1, $2, $3, now() + $4::interval)
		ON CONFLICT (key) DO UPDATE
		   SET value = EXCLUDED.value, expires_at = EXCLUDED.expires_at, updated_at = now()
		 WHERE http_idempotency_keys.expires_at <= now()
		RETURNING 1
	)
	SELECT EXISTS (SELECT 1 FROM claimed),
	       (SELECT value FROM http_idempotency_keys WHERE key = $1)`

func (s postgresIdempotencyStore) claim(ctx context.Context, key string, pending []byte, ttl time.Duration) ([]byte, bool, error) {
	var lastErr error
	for range idempotencyClaimAttempts {
		var claimed bool
		var existing []byte
		err := s.db.QueryRow(ctx, claimIdempotencyKeySQL, key, idempotencyTenant(ctx), pending, ttl).Scan(&claimed, &existing)
		switch {
		case err == nil && claimed:
			return nil, true, nil
		case err == nil && existing != nil:
			return existing, false, nil
		case err != nil && !isSerializationFailure(err):
			return nil, false, err
		}
		// The holder released the key, or committed it after this snapshot.
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("idempotency key churned during claim")
	}
	return nil, false, lastErr
}

func (s postgresIdempotencyStore) complete(ctx context.Context, key string, pending, done []byte, ttl time.Duration) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE http_idempotency_keys
		   SET value = $3, expires_at = now() + $4::interval, updated_at = now()
		 WHERE key = $1 AND value = $2`, key, pending, done, ttl)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errIdempotencyClaimLost
	}
	return nil
}

func (s postgresIdempotencyStore) release(ctx context.Context, key string, pending []byte) error {
	_, err := s.db.Exec(ctx, `DELETE FROM http_idempotency_keys WHERE key = $1 AND value = $2`, key, pending)
	return err
}

// idempotencyTenant is the tenant_id a record is stored under: the session's
// tenant, which row-level security compares, or NULL when there is none.
func idempotencyTenant(ctx context.Context) *uuid.UUID {
	id, err := uuid.Parse(strings.TrimSpace(tenant.FromContext(ctx).TenantID))
	if err != nil {
		return nil
	}
	return &id
}

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}
