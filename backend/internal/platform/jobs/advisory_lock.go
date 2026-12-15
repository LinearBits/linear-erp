package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func logAdvisoryLockWarn(ctx context.Context, event, jobKey string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		slog.String("job_key", jobKey),
		logging.ErrorAttr(err),
	)
}

// Per-job advisory-lock keys. Distinct constants keep destructive singleton
// maintenance jobs from colliding with each other while still ensuring only ONE
// replica runs a given job per tick in a multi-replica HA deployment.
const (
	advisoryLockKeyBackup    int64 = 0x6c62_6a6f_6201 // "lbjob" + 01
	advisoryLockKeyRetention int64 = 0x6c62_6a6f_6202
	advisoryLockKeyArchival  int64 = 0x6c62_6a6f_6203
	advisoryLockKeyCleanup   int64 = 0x6c62_6a6f_6205
)

const (
	advisoryLockAcquireTimeout = 30 * time.Second
	advisoryLockQueryTimeout   = 5 * time.Second
	advisoryLockReleaseTimeout = 5 * time.Second
)

// rawPool extracts the underlying *pgxpool.Pool from a dbpkg.Pool so that
// withJobLock can call Acquire on a dedicated pinned connection.
func rawPool(db dbpkg.Pool) *pgxpool.Pool {
	return dbpkg.UnwrapPgxPool(db)
}

type jobLockRunner func(
	context.Context,
	dbpkg.Pool,
	string,
	int64,
	func(context.Context),
) (bool, error)

type advisoryLockSession interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func tryJobAdvisoryLock(
	ctx context.Context,
	conn advisoryLockSession,
	lockKey int64,
	timeout time.Duration,
) (bool, error) {
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var locked bool
	if err := conn.QueryRow(queryCtx, "SELECT pg_try_advisory_lock($1)", lockKey).Scan(&locked); err != nil {
		return false, err
	}
	return locked, nil
}

func releaseJobAdvisoryLock(
	ctx context.Context,
	conn advisoryLockSession,
	lockKey int64,
	timeout time.Duration,
) error {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	_, err := conn.Exec(releaseCtx, "SELECT pg_advisory_unlock($1)", lockKey)
	return err
}

// withJobLock runs fn while holding a session-level Postgres advisory lock keyed
// by lockKey, on a dedicated pinned connection held for the duration of the run.
//
// It uses pg_try_advisory_lock (NON-blocking): if another replica already holds
// the lock the run is skipped and logged, rather than queuing behind it (which
// pg_advisory_lock would do). The lock is released and the connection returned
// when fn finishes. This gates destructive singleton maintenance jobs (backup,
// retention, archival, matview) so they execute on exactly one replica per tick.
//
// When db is nil (e.g. tests) the lock is a no-op and fn runs directly.
func withJobLock(ctx context.Context, db dbpkg.Pool, jobKey string, lockKey int64, fn func(context.Context)) (ran bool, resultErr error) {
	if db == nil {
		fn(ctx)
		return true, nil
	}

	pool := rawPool(db)
	if pool == nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "job.lock.unsupported_pool_type",
			slog.String("job_key", jobKey),
		)
		return false, fmt.Errorf("advisory lock requires a PostgreSQL pool")
	}

	acquireCtx, cancel := context.WithTimeout(ctx, advisoryLockAcquireTimeout)
	defer cancel()
	conn, err := pool.Acquire(acquireCtx)
	if err != nil {
		logAdvisoryLockWarn(ctx, "job.lock.acquire_conn_failed", jobKey, err)
		return false, fmt.Errorf("acquire advisory-lock connection: %w", err)
	}
	defer conn.Release()

	locked, err := tryJobAdvisoryLock(ctx, conn, lockKey, advisoryLockQueryTimeout)
	if err != nil {
		logAdvisoryLockWarn(ctx, "job.lock.try_lock_failed", jobKey, err)
		return false, fmt.Errorf("try advisory lock: %w", err)
	}
	if !locked {
		// Another replica holds the lock for this job; skip-and-log.
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.lock.skipped_not_leader",
			slog.String("job_key", jobKey),
		)
		return false, nil
	}
	// Release the session-level lock when the run completes. Use a background
	// context so unlock still issues even if ctx was cancelled mid-run; the
	// connection is the same pinned session that acquired the lock.
	defer func() {
		if err := releaseJobAdvisoryLock(ctx, conn, lockKey, advisoryLockReleaseTimeout); err != nil {
			logAdvisoryLockWarn(ctx, "job.lock.unlock_failed", jobKey, err)
			resultErr = errors.Join(resultErr, fmt.Errorf("release advisory lock: %w", err))
		}
	}()

	fn(ctx)
	return true, nil
}

func recordJobLockFailure(ctx context.Context, jobKey string, err error, health *JobHealthStore) {
	if err == nil {
		return
	}
	logging.InfraEvent(
		ctx, slog.LevelError, "job.lock.failed",
		slog.String("job_key", jobKey),
		logging.ErrorAttr(err),
	)
	observability.RecordBackgroundJobFailure(jobKey)
	if health != nil {
		health.RecordFailure(jobKey)
	}
}
