package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Platform-wide monthly AI budgets per tenant, overridable per tenant in
// ai_tenant_quotas and by AI_MONTHLY_CALL_LIMIT / AI_MONTHLY_TOKEN_LIMIT
// (0 = unlimited). Generous enough that normal use never meets them; they
// stop one tenant from running up the platform's LLM bill.
const (
	defaultMonthlyCallLimit  = 10_000
	defaultMonthlyTokenLimit = 20_000_000
)

// QuotaStore meters AI usage per tenant and calendar month (UTC).
type QuotaStore interface {
	// Reserve counts one call against the tenant's budget for the current
	// month in the statement that checks it, so concurrent calls cannot all
	// pass a budget that has one call left. It returns a RateLimited error
	// when the budget is used up.
	Reserve(ctx context.Context, tenantID string) error
	// Record adds calls and tokens to the tenant's monthly usage; calls -1
	// hands back a reserved call that spent nothing.
	Record(ctx context.Context, tenantID string, calls, tokens int) error
}

type pgQuotaStore struct {
	pool          db.Pool
	defaultCalls  int64
	defaultTokens int64
}

// NewQuotaStore returns the Postgres-backed AI quota store.
func NewQuotaStore(pool db.Pool) QuotaStore {
	return &pgQuotaStore{
		pool:          pool,
		defaultCalls:  envLimit("AI_MONTHLY_CALL_LIMIT", defaultMonthlyCallLimit),
		defaultTokens: envLimit("AI_MONTHLY_TOKEN_LIMIT", defaultMonthlyTokenLimit),
	}
}

func envLimit(name string, def int64) int64 {
	if v, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(name)), 10, 64); err == nil && v >= 0 {
		return v
	}
	return def
}

func monthStart(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func (s *pgQuotaStore) scoped(ctx context.Context, tenantID string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
}

// inTurn runs one write to the tenant's usage row so that it waits for another
// one. At the pool's repeatable read Postgres would refuse it instead.
func (s *pgQuotaStore) inTurn(ctx context.Context, write func(ctx context.Context) error) error {
	return postgres.NewTxManager(s.pool).WithReadCommittedTx(ctx, func(ctx context.Context, _ db.Tx) error { return write(ctx) })
}

// PeriodQuotaStore extends QuotaStore by returning and accepting the exact
// UTC month that was reserved, so calls crossing a month boundary settle in
// the period they were charged to.
type PeriodQuotaStore interface {
	ReservePeriod(ctx context.Context, tenantID string) (time.Time, error)
	RecordPeriod(ctx context.Context, tenantID string, period time.Time, calls, tokens int) error
}

func (s *pgQuotaStore) Reserve(ctx context.Context, tenantID string) error {
	_, err := s.ReservePeriod(ctx, tenantID)
	return err
}

func (s *pgQuotaStore) ReservePeriod(ctx context.Context, tenantID string) (time.Time, error) {
	ctx = s.scoped(ctx, tenantID)
	period := monthStart(time.Now())
	// The conflicting usage row is locked while the WHERE is evaluated, so
	// each reservation sees the ones before it.
	var calls int64
	err := s.inTurn(ctx, func(ctx context.Context) error {
		return postgres.Querier(ctx, s.pool).QueryRow(ctx, `
			WITH lim AS (
				SELECT COALESCE(q.monthly_call_limit::bigint, $3::bigint) AS calls,
				       COALESCE(q.monthly_token_limit, $4::bigint) AS tokens
				FROM (SELECT $1::uuid AS tenant_id) t
				LEFT JOIN ai_tenant_quotas q ON q.tenant_id = t.tenant_id
			)
			INSERT INTO ai_usage_monthly AS u (tenant_id, period, calls, tokens, updated_at)
			VALUES ($1, $2, 1, 0, NOW())
			ON CONFLICT (tenant_id, period) DO UPDATE SET calls = u.calls + 1, updated_at = NOW()
			WHERE ((SELECT calls FROM lim) <= 0 OR u.calls < (SELECT calls FROM lim))
			  AND ((SELECT tokens FROM lim) <= 0 OR u.tokens < (SELECT tokens FROM lim))
			RETURNING u.calls`,
			tenantID, period, s.defaultCalls, s.defaultTokens).Scan(&calls)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if checkErr := s.Check(ctx, tenantID); checkErr != nil {
			return time.Time{}, checkErr
		}
		return time.Time{}, apperr.RateLimited("this workspace has used its monthly AI budget").WithDetails(map[string]any{"reason": "ai_quota_exceeded"})
	}
	if err != nil {
		// An unreadable budget fails closed: the call could not be metered.
		return time.Time{}, fmt.Errorf("reserve AI budget: %w", err)
	}
	return period, nil
}

// Check returns a RateLimited error, saying which budget, when the tenant's
// budget for the current month is used up.
func (s *pgQuotaStore) Check(ctx context.Context, tenantID string) error {
	ctx = s.scoped(ctx, tenantID)
	period := monthStart(time.Now())
	var callLimit, tokenLimit *int64
	var calls, tokens int64
	err := postgres.Querier(ctx, s.pool).QueryRow(ctx, `
		SELECT q.monthly_call_limit, q.monthly_token_limit,
		       COALESCE(u.calls, 0), COALESCE(u.tokens, 0)
		FROM (SELECT $1::uuid AS tenant_id) t
		LEFT JOIN ai_tenant_quotas q ON q.tenant_id = t.tenant_id
		LEFT JOIN ai_usage_monthly u ON u.tenant_id = t.tenant_id AND u.period = $2`,
		tenantID, period).Scan(&callLimit, &tokenLimit, &calls, &tokens)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		// An unreadable budget fails closed: the call could not be metered.
		return fmt.Errorf("read AI budget: %w", err)
	}
	maxCalls, maxTokens := s.defaultCalls, s.defaultTokens
	if callLimit != nil {
		maxCalls = *callLimit
	}
	if tokenLimit != nil {
		maxTokens = *tokenLimit
	}
	resets := period.AddDate(0, 1, 0).Format("2006-01-02")
	switch {
	case maxCalls > 0 && calls >= maxCalls:
		return quotaExceeded(fmt.Sprintf("this workspace has used its monthly AI request budget (%d of %d requests); it resets on %s", calls, maxCalls, resets), calls, maxCalls, "calls", resets)
	case maxTokens > 0 && tokens >= maxTokens:
		return quotaExceeded(fmt.Sprintf("this workspace has used its monthly AI token budget (%d of %d tokens); it resets on %s", tokens, maxTokens, resets), tokens, maxTokens, "tokens", resets)
	}
	return nil
}

func quotaExceeded(msg string, used, limit int64, kind, resets string) error {
	return apperr.RateLimited(msg).WithDetails(map[string]any{
		"reason": "ai_quota_exceeded", "quota": kind, "used": used, "limit": limit, "resets_on": resets,
	})
}

func (s *pgQuotaStore) Record(ctx context.Context, tenantID string, calls, tokens int) error {
	return s.RecordPeriod(ctx, tenantID, monthStart(time.Now()), calls, tokens)
}

func (s *pgQuotaStore) RecordPeriod(ctx context.Context, tenantID string, period time.Time, calls, tokens int) error {
	ctx = s.scoped(ctx, tenantID)
	if period.IsZero() {
		period = monthStart(time.Now())
	} else {
		period = monthStart(period)
	}
	if tokens < 0 {
		tokens = 0
	}
	return s.inTurn(ctx, func(ctx context.Context) error {
		_, err := postgres.Querier(ctx, s.pool).Exec(ctx, `
			INSERT INTO ai_usage_monthly (tenant_id, period, calls, tokens, updated_at)
			VALUES ($1, $2, GREATEST($4::int, 0), $3, NOW())
			ON CONFLICT (tenant_id, period) DO UPDATE SET
			  calls = GREATEST(ai_usage_monthly.calls + $4::int, 0),
			  tokens = ai_usage_monthly.tokens + EXCLUDED.tokens,
			  updated_at = NOW()`,
			tenantID, period, int64(tokens), calls)
		return err
	})
}

func (s *defaultService) reserveCall(ctx context.Context, tenantID string) (time.Time, error) {
	if pq, ok := s.quota.(PeriodQuotaStore); ok {
		return pq.ReservePeriod(ctx, tenantID)
	}
	return time.Time{}, s.quota.Reserve(ctx, tenantID)
}

// settleCall completes a reserved call: its tokens are added, and a call
// that failed before the provider spent anything hands its reservation back
// to the exact period it was charged to.
func (s *defaultService) settleCall(ctx context.Context, tenantID string, period time.Time, tokens int, failed bool) {
	calls := 0
	if failed && tokens <= 0 {
		calls = -1
	}
	if calls == 0 && tokens <= 0 {
		return
	}
	var err error
	if pq, ok := s.quota.(PeriodQuotaStore); ok && !period.IsZero() {
		err = pq.RecordPeriod(context.WithoutCancel(ctx), tenantID, period, calls, tokens)
	} else {
		err = s.quota.Record(context.WithoutCancel(ctx), tenantID, calls, tokens)
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "ai.quota.record_failed", logging.ErrorAttr(err))
	}
}

// metered runs one LLM call under the calling tenant's AI budget and records
// it. A call with no tenant in scope is refused, since it could not be
// metered.
func (s *defaultService) metered(ctx context.Context, call func() (int, error)) error {
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if tenantID == "" {
		return apperr.Forbidden("AI requests run in a workspace")
	}
	period, err := s.reserveCall(ctx, tenantID)
	if err != nil {
		return err
	}
	tokens, err := call()
	// A call that failed after the provider answered (a declined request, an
	// answer that could not be used) still spent its tokens.
	s.settleCall(ctx, tenantID, period, tokens, err != nil)
	return err
}
