package credentials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TokenKind names what a single-use emailed token authorizes.
type TokenKind string

const (
	TokenPasswordReset TokenKind = "password_reset"
	TokenEmailVerify   TokenKind = "email_verify"
)

// TokenStore keeps single-use emailed tokens by hash. The raw token only
// ever exists in the email link.
type TokenStore interface {
	// Issue stores tokenHash for the user, replacing the user's earlier tokens
	// of the same kind so only the newest link works.
	Issue(ctx context.Context, kind TokenKind, userID, tenantID, tokenHash string, expiresAt time.Time) error
	// Consume deletes an unexpired token and returns whom it was issued to.
	// ok is false for an unknown, expired or already-used token.
	Consume(ctx context.Context, kind TokenKind, tokenHash string) (holder TokenHolder, ok bool, err error)
	// Revoke deletes the user's unused tokens of kind: links already sent
	// stop working.
	Revoke(ctx context.Context, kind TokenKind, userID string) error
}

// TokenHolder is the user a token was issued to.
type TokenHolder struct {
	UserID   string
	TenantID string
}

func authTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// PostgresTokenStore stores tokens in auth_tokens. Requests carrying a
// token are anonymous and often tenant-less (the apex domain), and the token
// hash is the secret that selects the row, so reads and writes bypass RLS.
type PostgresTokenStore struct{ pool db.Pool }

// NewPostgresTokenStore returns the token store backed by auth_tokens.
func NewPostgresTokenStore(pool db.Pool) PostgresTokenStore {
	return PostgresTokenStore{pool: pool}
}

func (st PostgresTokenStore) Issue(ctx context.Context, kind TokenKind, userID, tenantID, tokenHash string, expiresAt time.Time) error {
	// Issuing also deletes a bounded batch of expired tokens, whoever they
	// belong to, so links that are never used do not accumulate.
	_, err := st.pool.Exec(tenant.BypassContext(ctx),
		`WITH pruned AS (
		   DELETE FROM auth_tokens
		   WHERE token_hash IN (
		     SELECT token_hash FROM auth_tokens
		     WHERE expires_at < now()
		     LIMIT 100
		     FOR UPDATE SKIP LOCKED
		   )
		 ), replaced AS (
		   DELETE FROM auth_tokens WHERE user_id = $1 AND token_type = $2
		 )
		 INSERT INTO auth_tokens (token_hash, user_id, tenant_id, token_type, expires_at)
		 VALUES ($3, $1, NULLIF($4, '')::uuid, $2, $5)`,
		userID, string(kind), tokenHash, strings.TrimSpace(tenantID), expiresAt,
	)
	if err != nil {
		return fmt.Errorf("issue %s token: %w", kind, err)
	}
	return nil
}

func (st PostgresTokenStore) Consume(ctx context.Context, kind TokenKind, tokenHash string) (TokenHolder, bool, error) {
	var holder TokenHolder
	err := st.pool.QueryRow(tenant.BypassContext(ctx),
		`DELETE FROM auth_tokens
		 WHERE token_hash = $1 AND token_type = $2 AND expires_at > now()
		 RETURNING user_id, COALESCE(tenant_id::text, '')`,
		tokenHash, string(kind),
	).Scan(&holder.UserID, &holder.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenHolder{}, false, nil
	}
	if err != nil {
		return TokenHolder{}, false, fmt.Errorf("consume %s token: %w", kind, err)
	}
	return holder, true, nil
}

func (st PostgresTokenStore) Revoke(ctx context.Context, kind TokenKind, userID string) error {
	_, err := st.pool.Exec(tenant.BypassContext(ctx),
		`DELETE FROM auth_tokens WHERE user_id = $1 AND token_type = $2`,
		userID, string(kind),
	)
	if err != nil {
		return fmt.Errorf("revoke %s tokens: %w", kind, err)
	}
	return nil
}

// holderContext scopes ctx to the holder of a consumed token: the request
// is anonymous, and the token is the proof of who is acting. A user without
// a tenant (a platform account) is reached through the RLS bypass; queries
// still select that one user by id.
func holderContext(ctx context.Context, holder TokenHolder) context.Context {
	if holder.TenantID == "" {
		return tenant.BypassContext(ctx)
	}
	return tenant.WithScope(ctx, tenant.Scope{TenantID: holder.TenantID, UserID: holder.UserID})
}
