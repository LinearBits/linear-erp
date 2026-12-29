package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var safeTableName = regexp.MustCompile(`^[a-z0-9_]+$`)

// RetentionHook is a suite-owned retention subjob executed under the global
// retention advisory lock and tenant bypass context.
type RetentionHook struct {
	Name string
	Run  func(ctx context.Context, db dbpkg.Pool) error
}

// RetentionConfig controls the audit log, file, and soft-delete retention jobs.
type RetentionConfig struct {
	AuditRetentionDays      int
	FileRetentionDays       int
	SoftDeleteRetentionDays int // hard-delete rows where deleted_at is older than this (0 = skip)
	Interval                time.Duration
	ExtraSubjobs            []RetentionHook
}

type retentionSubjob struct {
	name string
	run  func() error
}

type retentionRunResult struct {
	err               error
	failedSubjobNames []string
}

func (result retentionRunResult) completion() (string, slog.Level) {
	if result.err != nil {
		return "failed", slog.LevelError
	}
	return "ok", slog.LevelInfo
}

func executeRetentionSubjobs(subjobs []retentionSubjob) retentionRunResult {
	var (
		errs   []error
		failed []string
	)
	for _, subjob := range subjobs {
		if err := subjob.run(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", subjob.name, err))
			failed = append(failed, subjob.name)
		}
	}
	return retentionRunResult{
		err:               errors.Join(errs...),
		failedSubjobNames: failed,
	}
}

func addRetentionFailure(result retentionRunResult, name string, err error) retentionRunResult {
	if err == nil {
		return result
	}
	result.err = errors.Join(result.err, fmt.Errorf("%s: %w", name, err))
	result.failedSubjobNames = append(result.failedSubjobNames, name)
	return result
}

// StartRetentionJobs launches daily background jobs for:
//   - Audit log retention: deletes audit entries past the period their workspace
//     chose, or past AuditRetentionDays where it chose none
//   - Deleted documents: hard-deletes documents soft-deleted more than FileRetentionDays ago
//   - Document locks: deletes locks that expired more than a day ago
//   - Idempotency keys: deletes the stored answers of keyed writes once they expire
//   - Job runs: deletes the record of background job runs after 90 days
//   - Soft-delete cleanup: hard-deletes rows with deleted_at older than SoftDeleteRetentionDays
//   - Workflow run history: each company's finished runs older than its own
//     window (Settings > Workflow); a company without one keeps every run
//
// If health is non-nil, it records the outcome of each run.
//
// Repair 1: this job used to run on the raw root context, with no
// tenant.Scope at all. audit_logs and documents are under FORCE ROW LEVEL
// SECURITY and retention is intentionally global (see purgeOldSoftDeletes),
// so every DELETE here silently matched zero rows: no error, no rows
// purged, logged as a clean run forever.
func StartRetentionJobs(ctx context.Context, db dbpkg.Pool, cfg RetentionConfig, health *JobHealthStore) {
	ctx = tenant.BypassContext(ctx)
	cfg.AuditRetentionDays = audit.EffectiveRetentionDays(cfg.AuditRetentionDays)
	if cfg.FileRetentionDays <= 0 {
		cfg.FileRetentionDays = 30
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 24 * time.Hour
	}

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.retention.loop_started",
		slog.String("job_key", "retention"),
		slog.Int("audit_retention_days", cfg.AuditRetentionDays),
		slog.Int("file_retention_days", cfg.FileRetentionDays),
		slog.Int("soft_delete_retention_days", cfg.SoftDeleteRetentionDays),
		slog.Duration("interval", cfg.Interval),
	)

	wake, unregister := registerRunnable("retention", nil)
	defer unregister()

	runOnce := func(by RunStarter) {
		runID := uuid.New().String()
		log := logging.L(ctx).With("run_id", runID, "job", "retention")
		started := time.Now()
		effectiveSoftDeleteRetentionDays := cfg.SoftDeleteRetentionDays
		if override, ok := loadSoftDeleteRetentionDaysOverride(ctx, db); ok && override > effectiveSoftDeleteRetentionDays {
			// The override may only RAISE the retention window (delay hard-delete),
			// never lower it below the platform-configured floor — a smaller value
			// would hard-delete data sooner than the platform intends.
			effectiveSoftDeleteRetentionDays = override
		}
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.started",
			slog.String("job_key", "retention"),
			slog.String("run_id", runID),
			slog.Int("soft_delete_retention_days_effective", effectiveSoftDeleteRetentionDays),
		)
		// Single-replica gate: retention issues destructive global DELETEs;
		// running concurrently on every replica multiplies the load and races
		// the same rows. The advisory lock makes it run on one replica per tick.
		var result retentionRunResult
		ran, lockErr := withJobLock(ctx, db, "retention", advisoryLockKeyRetention, func(lockCtx context.Context) {
			subjobs := []retentionSubjob{
				{name: "audit", run: func() error {
					return purgeOldAuditLogs(lockCtx, db, cfg.AuditRetentionDays)
				}},
				{name: "document_locks", run: func() error {
					return purgeExpiredDocumentLocks(lockCtx, db)
				}},
				{name: "stripe_events", run: func() error {
					return purgeProcessedStripeEvents(lockCtx, db)
				}},
				{name: "idempotency_keys", run: func() error {
					return purgeExpiredIdempotencyKeys(lockCtx, db)
				}},
				{name: "job_runs", run: func() error {
					return purgeOldJobRuns(lockCtx, db)
				}},
			}
			for _, extra := range cfg.ExtraSubjobs {
				hook := extra
				if hook.Run == nil {
					continue
				}
				subjobs = append(subjobs, retentionSubjob{name: hook.Name, run: func() error {
					return hook.Run(lockCtx, db)
				}})
			}
			if effectiveSoftDeleteRetentionDays > 0 {
				subjobs = append(subjobs, retentionSubjob{name: "soft_delete", run: func() error {
					return purgeOldSoftDeletes(lockCtx, db, effectiveSoftDeleteRetentionDays, log)
				}})
			}
			if err := recordRun(lockCtx, db, "retention", by, func() error {
				result = executeRetentionSubjobs(subjobs)
				return result.err
			}); err != nil {
				log.WarnContext(lockCtx, "job.retention.record_run_failed", slog.String("job_key", "retention"), logging.ErrorAttr(err))
			}
		})
		result = addRetentionFailure(result, "lock", lockErr)
		if !ran && lockErr == nil {
			return
		}
		if health != nil {
			if result.err != nil {
				health.RecordFailure("retention")
			} else {
				health.RecordSuccess("retention")
			}
		}
		elapsed := time.Since(started)
		status, level := result.completion()
		attrs := []slog.Attr{
			slog.String("job_key", "retention"),
			slog.String("run_id", runID),
			slog.String("status", status),
			slog.Int("failed_subjob_count", len(result.failedSubjobNames)),
			slog.Duration("duration", elapsed),
			slog.Int64("latency_ms", elapsed.Milliseconds()),
		}
		if result.err != nil {
			attrs = append(
				attrs,
				slog.String("failed_subjobs", strings.Join(result.failedSubjobNames, ",")),
				logging.ErrorAttr(result.err),
			)
			observability.RecordBackgroundJobFailure("retention")
		}
		logging.InfraEvent(
			ctx, level, "job.retention.completed",
			attrs...,
		)
	}

	recoverTick(ctx, "job.retention.tick", func() { runOnce(StartedBySchedule) })
	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(
				ctx, slog.LevelInfo, "job.retention.stopped",
				slog.String("job_key", "retention"),
			)
			return
		case <-wake:
			recoverTick(ctx, "job.retention.tick", func() { runOnce(StartedByOperator) })
		case <-ticker.C:
			recoverTick(ctx, "job.retention.tick", func() { runOnce(StartedBySchedule) })
		}
	}
}

func loadSoftDeleteRetentionDaysOverride(ctx context.Context, db dbpkg.Pool) (int, bool) {
	var raw string
	// Scope to a platform-level (NULL-tenant) row only. purgeOldSoftDeletes is
	// intentionally GLOBAL (deletes across every tenant), so a tenant-writable,
	// unscoped value must never govern it — otherwise any tenant setting a small
	// value would prematurely hard-delete every other tenant's soft-deleted data.
	err := db.QueryRow(ctx, `
		SELECT setting_value::text
		FROM system_settings
		WHERE deleted_at IS NULL
		  AND setting_key = 'soft_delete_retention_days'
		  AND tenant_id IS NULL
		ORDER BY updated_at DESC NULLS LAST, created_at DESC NULLS LAST
		LIMIT 1
	`).Scan(&raw)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.retention.load_override_failed",
				slog.String("job_key", "retention"),
				logging.ErrorAttr(err),
			)
		}
		return 0, false
	}
	parsed, parseErr := strconv.Atoi(strings.Trim(strings.TrimSpace(raw), `"`))
	if parseErr != nil || parsed < 0 {
		if parseErr != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.retention.invalid_override_value",
				slog.String("job_key", "retention"),
				slog.String("raw_value", raw),
				logging.ErrorAttr(parseErr),
			)
		}
		return 0, false
	}
	return parsed, true
}
