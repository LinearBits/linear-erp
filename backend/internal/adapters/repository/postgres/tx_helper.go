package postgres

import (
	"context"
	"errors"
	"log/slog"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// Every waiter on a row fails when its holder commits, so a burst on one row
	// (a company's document series) needs several rounds. The waits add up to
	// about a second.
	defaultTxRetryAttempts = 10
	defaultTxRetryBackoff  = 25 * time.Millisecond
	maxTxRetryBackoff      = 200 * time.Millisecond
)

type txRetryConfig struct {
	txOptions      pgx.TxOptions
	attempts       int
	initialBackoff time.Duration
}

var (
	// txRetriesTotal counts transaction retry attempts by SQLSTATE code.
	txRetriesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_repo_tx_retries_total",
		Help: "Total transaction retry attempts by SQLSTATE code.",
	}, []string{"code"})

	// txRollbackFailedTotal counts rollbacks that themselves failed.
	txRollbackFailedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "linearbits_repo_tx_rollback_failed_total",
		Help: "Total rollbacks that returned an error.",
	})
)

// pgErrCode extracts the SQLSTATE code from an error, or "unknown".
func pgErrCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return "unknown"
}

func WithTxRetry(ctx context.Context, pool db.Pool, fn func(tx pgx.Tx) error) error {
	return withTxRetryConfig(ctx, pool, txRetryConfig{}, fn)
}

func WithTx(ctx context.Context, pool db.Pool, fn func(tx pgx.Tx) error) error {
	return WithTxRetry(ctx, pool, fn)
}

// jitteredBackoff returns a randomized backoff in the range [backoff/2, backoff)
// (full base + randomized half). Jitter avoids a thundering herd where many
// goroutines contending on the same rows retry on synchronized boundaries and
// re-collide. It preserves the exponential growth of the base backoff while
// desynchronizing the actual wait.
func jitteredBackoff(backoff time.Duration) time.Duration {
	if backoff <= 0 {
		return backoff
	}
	half := backoff / 2
	//nolint:gosec // G404: non-security retry jitter.
	return half + time.Duration(rand.Int63n(int64(half)+1))
}

// RunInTx executes fn on the active transaction from ctx when present (e.g. ProcessSaleTransaction),
// otherwise it begins a new transaction on pool. The ambient transaction is joined as-is; failures
// abort the outer transaction.
func RunInTx(ctx context.Context, pool db.Pool, fn func(tx pgx.Tx) error) error {
	if tx := db.TxFromContext(ctx); tx != nil {
		return fn(tx)
	}
	return WithTx(ctx, pool, fn)
}

func WithTxOnce(ctx context.Context, pool db.Pool, fn func(tx pgx.Tx) error) error {
	return WithTxOnceOptions(ctx, pool, pgx.TxOptions{}, fn)
}

func WithTxOnceOptions(ctx context.Context, pool db.Pool, opts pgx.TxOptions, fn func(tx pgx.Tx) error) error {
	began := time.Now()
	tx, err := pool.BeginTx(ctx, opts)
	if err != nil {
		logging.LogInfraFailure(ctx, "db.tx.begin_failed", "postgres.WithTxOnceOptions", "begin", err)
		return err
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			txRollbackFailedTotal.Inc()
			logging.InfraEvent(
				ctx, slog.LevelWarn, "db.tx.rollback_failed",
				logging.ErrorAttr(rbErr),
				slog.String(logging.FieldFailureStep, "rollback_after_fn_error"),
			)
		}
	}()
	if err := fn(db.BegunAt(tx, began)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		logging.LogInfraFailure(ctx, "db.tx.commit_failed", "postgres.WithTxOnceOptions", "commit", err)
		return err
	}
	committed = true
	return nil
}

func WithTxRetryOptions(ctx context.Context, pool db.Pool, opts pgx.TxOptions, fn func(tx pgx.Tx) error) error {
	return withTxRetryConfig(ctx, pool, txRetryConfig{txOptions: opts}, fn)
}

func withTxRetryConfig(ctx context.Context, pool db.Pool, cfg txRetryConfig, fn func(tx pgx.Tx) error) error {
	if cfg.attempts <= 0 {
		cfg.attempts = defaultTxRetryAttempts
	}
	if cfg.initialBackoff <= 0 {
		cfg.initialBackoff = defaultTxRetryBackoff
	}
	backoff := cfg.initialBackoff
	var lastErr error
	for attempt := 1; attempt <= cfg.attempts; attempt++ {
		lastErr = WithTxOnceOptions(ctx, pool, cfg.txOptions, fn)
		if lastErr == nil {
			return nil
		}
		if !IsRetryableTxError(lastErr) || attempt == cfg.attempts {
			return lastErr
		}
		txRetriesTotal.WithLabelValues(pgErrCode(lastErr)).Inc()
		logging.InfraEvent(
			ctx, slog.LevelWarn, "db.tx.retry",
			logging.ErrorAttr(lastErr),
			slog.Int("attempt", attempt),
			slog.Duration("backoff", backoff),
		)
		if err := safe.SleepContext(ctx, jitteredBackoff(backoff)); err != nil {
			return err
		}
		backoff = min(backoff*2, maxTxRetryBackoff)
	}
	return lastErr
}

func WithSerializableTx(ctx context.Context, pool db.Pool, fn func(tx pgx.Tx) error) error {
	return WithTxRetryOptions(ctx, pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, fn)
}

// RetryOnSerializationFailure re-runs fn while it returns a retryable
// transaction error (serialization failure / deadlock).
//
// Pool statements run at REPEATABLE READ (see db.ApplyDefaultRuntimeParams), so
// even a single autocommit statement fails when a concurrent writer updated the
// same row. Use this for one idempotent statement that owns its transaction.
// Inside an explicit transaction the whole transaction is already aborted, so
// its owner must retry instead — use WithTxRetry there.
func RetryOnSerializationFailure(ctx context.Context, fn func() error) error {
	backoff := defaultTxRetryBackoff
	var lastErr error
	for attempt := 1; attempt <= defaultTxRetryAttempts; attempt++ {
		lastErr = fn()
		if lastErr == nil {
			return nil
		}
		if !IsRetryableTxError(lastErr) || attempt == defaultTxRetryAttempts {
			return lastErr
		}
		txRetriesTotal.WithLabelValues(pgErrCode(lastErr)).Inc()
		logging.InfraEvent(
			ctx, slog.LevelWarn, "db.statement.retry",
			logging.ErrorAttr(lastErr),
			slog.Int("attempt", attempt),
			slog.Duration("backoff", backoff),
		)
		if err := safe.SleepContext(ctx, jitteredBackoff(backoff)); err != nil {
			return err
		}
		backoff = min(backoff*2, maxTxRetryBackoff)
	}
	return lastErr
}

func IsRetryableTxError(err error) bool {
	if errors.Is(err, db.ErrStaleSnapshot) {
		return true
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	// 40001: serialization_failure
	// 40P01: deadlock_detected
	// Note: 23505 (unique_violation) is intentionally NOT auto-retryable. A
	// blanket whole-transaction retry blindly re-runs the (possibly
	// non-idempotent) fn closure, which can double-apply side effects (outbox
	// enqueues, counter increments, ID generation) and will recur anyway
	// unless the closure reconciles state. Read-then-create closures that
	// truly need retry-on-conflict must handle it explicitly.
	return pgErr.Code == "40001" || pgErr.Code == "40P01"
}
