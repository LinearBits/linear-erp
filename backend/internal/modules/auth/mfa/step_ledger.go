package mfa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PostgresStepLedger stores consumed steps in auth_totp_used_steps. The key is
// the server-verified user id, so the write bypasses RLS: MFA runs before any
// tenant is on the context for tenant-less and cross-tenant logins.
type PostgresStepLedger struct{ pool db.Pool }

// NewPostgresStepLedger returns the durable ledger of consumed TOTP steps.
func NewPostgresStepLedger(pool db.Pool) PostgresStepLedger {
	return PostgresStepLedger{pool: pool}
}

// Claim records the step and reports whether it was not yet recorded.
func (l PostgresStepLedger) Claim(ctx context.Context, userID, tenantID string, step int64) (bool, error) {
	// Each claim also deletes a bounded batch of rows older than any code's
	// acceptance window, whoever they belong to, so rows of users who never
	// sign in again (or were deleted) do not accumulate. SKIP LOCKED keeps
	// concurrent logins from queueing on the same stale rows.
	tag, err := l.pool.Exec(tenant.BypassContext(ctx),
		`WITH pruned AS (
		   DELETE FROM auth_totp_used_steps
		   WHERE (user_id, step) IN (
		     SELECT user_id, step FROM auth_totp_used_steps
		     WHERE used_at < now() - interval '1 hour'
		     LIMIT 100
		     FOR UPDATE SKIP LOCKED
		   )
		 )
		 INSERT INTO auth_totp_used_steps (user_id, step, tenant_id)
		 VALUES ($1, $2, NULLIF($3, '')::uuid)
		 ON CONFLICT (user_id, step) DO NOTHING`,
		userID, step, strings.TrimSpace(tenantID),
	)
	if err != nil {
		return false, fmt.Errorf("claim totp step: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// claimStep marks a TOTP time-step as consumed for the user, atomically, so
// one code authorizes one login or approval even under concurrency.
//
// The step is claimed in Redis (through the rate limiter) and in the durable
// Postgres ledger. A refusal from either store rejects the code. A store that
// errors is skipped, so a Redis outage does not fail every MFA login while
// replay stays blocked by the ledger; when both stores error the check fails
// closed.
func (s *Service) claimStep(ctx context.Context, userID, tenantID string, step int64) bool {
	answered := false

	key := fmt.Sprintf("auth:totp_step:%s:%d", userID, step)
	var claimed bool
	var err error
	if strict, ok := s.rateLimiter.(strictRateLimiter); ok {
		claimed, err = strict.TryAllow(ctx, key, 1, stepClaimWindow)
	} else {
		claimed, err = s.rateLimiter.Allow(ctx, key, 1, stepClaimWindow)
	}
	switch {
	case err != nil:
		logStepStoreError(ctx, "redis", err)
	case !claimed:
		return false
	default:
		answered = true
	}

	claimed, err = s.steps.Claim(ctx, userID, tenantID, step)
	switch {
	case err != nil:
		logStepStoreError(ctx, "postgres", err)
	case !claimed:
		return false
	default:
		answered = true
	}

	return answered
}

func logStepStoreError(ctx context.Context, store string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "auth.totp_step_claim.store_failed",
		logging.ErrorAttr(err),
		slog.String("store", store),
		slog.String(logging.FieldFailureLocation, "auth.mfa.claimStep"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
	)
}
