package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// archivalSafeTableName restricts table names to alphanumeric and underscore (no SQL injection).
var archivalSafeTableName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

const (
	archivalBatchSize = 1000
	archiveSuffix     = "_archive"
	auditLogTable     = "audit_logs"
)

// ArchivalConfig configures the data archival job. When Enabled is false, a run
// does nothing and records health (see docs/archival.md).
type ArchivalConfig struct {
	Enabled       bool
	Interval      time.Duration
	RetentionDays int      // copy/delete rows older than this many days (0 = use default 365)
	Tables        []string // base table names to archive (e.g. "audit_logs"); archive table must exist as table_archive
}

// StartArchivalJob runs a periodic archival job. When enabled, it copies rows older
// than RetentionDays from configured tables to *_archive tables, then deletes them.
// See docs/archival.md.
//
// Repair 1: this job used to run on the raw root context with no
// tenant.Scope. Archived tables such as audit_logs are under FORCE ROW LEVEL
// SECURITY, so the select/insert/delete in archiveTableBatch silently
// matched zero rows without a bypass scope -- a clean-looking run that
// archives and deletes nothing.
func StartArchivalJob(ctx context.Context, db dbpkg.Pool, cfg ArchivalConfig, health *JobHealthStore) {
	ctx = tenant.BypassContext(ctx)
	if cfg.Interval <= 0 {
		cfg.Interval = 24 * time.Hour
	}
	if cfg.RetentionDays <= 0 {
		cfg.RetentionDays = 365
	}
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.archival.loop_started",
		slog.String("job_key", "archival"),
		slog.Bool("enabled", cfg.Enabled),
		slog.String("interval", cfg.Interval.String()),
		slog.Int("retention_days", cfg.RetentionDays),
		slog.Any("tables", cfg.Tables),
	)

	// Per-run timeout prevents a slow DB from hanging the job indefinitely.
	// Defaulted to 4× the interval so a single slow run doesn't crowd out the next.
	runTimeout := cfg.Interval * 4
	if runTimeout <= 0 || runTimeout > 6*time.Hour {
		runTimeout = 2 * time.Hour
	}

	wake, unregister := registerRunnable("archival", nil)
	defer unregister()

	runOnce := func(by RunStarter) {
		runID := uuid.New().String()
		started := time.Now()
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.archival.started",
			slog.String("job_key", "archival"),
			slog.String("run_id", runID),
		)
		runCtx, cancel := context.WithTimeout(ctx, runTimeout)
		defer cancel()
		// Single-replica gate: archival selects ids then deletes them; running on
		// multiple replicas races two pods onto the same id batch, causing
		// duplicate-INSERT conflicts. The advisory lock makes archival run on
		// exactly one replica per tick.
		var passErr error
		ran, lockErr := withJobLock(runCtx, db, "archival", advisoryLockKeyArchival, func(lockCtx context.Context) {
			passErr = recordRun(lockCtx, db, "archival", by, func() error {
				return runArchivalPass(lockCtx, db, cfg)
			})
		})
		if lockErr != nil {
			recordJobLockFailure(ctx, "archival", lockErr, health)
			return
		}
		if !ran {
			// Another replica owns this tick; nothing else to record.
			return
		}
		elapsed := time.Since(started)
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.archival.completed",
			slog.String("job_key", "archival"),
			slog.String("run_id", runID),
			slog.Duration("duration", elapsed),
			slog.Int64("latency_ms", elapsed.Milliseconds()),
			slog.Bool("had_failures", passErr != nil),
		)
		// A per-table failure fails the run, so readiness probes reflect partial
		// archival failures rather than reporting healthy.
		if health != nil {
			if passErr != nil {
				health.RecordFailure("archival")
			} else {
				health.RecordSuccess("archival")
			}
		}
	}

	recoverTick(ctx, "job.archival.tick", func() { runOnce(StartedBySchedule) })
	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(
				ctx, slog.LevelInfo, "job.archival.stopped",
				slog.String("job_key", "archival"),
			)
			return
		case <-wake:
			recoverTick(ctx, "job.archival.tick", func() { runOnce(StartedByOperator) })
		case <-ticker.C:
			recoverTick(ctx, "job.archival.tick", func() { runOnce(StartedBySchedule) })
		}
	}
}

// runArchivalPass performs one archival run: for each configured table it copies
// the rows older than retention to table_archive, then deletes them, in batches.
// It does nothing when archival is off. The error names every table it could not
// archive, one without an archive table included: rows nobody moves are rows the
// setting promised were safe.
func runArchivalPass(ctx context.Context, db dbpkg.Pool, cfg ArchivalConfig) error {
	if !cfg.Enabled {
		logging.InfraEvent(
			ctx, slog.LevelDebug, "job.archival.skipped_disabled",
			slog.String("job_key", "archival"),
		)
		return nil
	}
	var failures []error
	for _, base := range cfg.Tables {
		base = strings.TrimSpace(base)
		archived, err := archiveTable(ctx, db, base, cfg.RetentionDays)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "job.archival.table_failed",
				slog.String("job_key", "archival"),
				slog.String("table", base),
				logging.ErrorAttr(err),
			)
			observability.RecordBackgroundJobFailure("archival")
			failures = append(failures, fmt.Errorf("archive %s: %w", base, err))
			continue
		}
		if archived > 0 {
			logging.LogAuditTrail(
				ctx, "job.archival.table_archived", "Archival", base, "archive_batch",
				slog.String("job_key", "archival"),
				slog.Int("archived_count", archived),
			)
		}
	}
	return errors.Join(failures...)
}

func archiveTable(ctx context.Context, db dbpkg.Pool, base string, retentionDays int) (int, error) {
	archive := base + archiveSuffix
	if !archivalSafeTableName.MatchString(base) {
		return 0, errors.New("not a table name")
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT to_regclass(quote_ident($1)) IS NOT NULL`, archive).Scan(&exists); err != nil {
		return 0, fmt.Errorf("look for %s: %w", archive, err)
	}
	if !exists {
		return 0, fmt.Errorf("%s does not exist", archive)
	}
	if base == auditLogTable {
		moved, err := drainAuditRows(ctx, db, `SELECT archive_audit_logs($1, $2)`, retentionDays)
		return int(moved), err
	}
	return archiveOldRows(ctx, db, base, archive, time.Now().UTC().AddDate(0, 0, -retentionDays))
}

func archiveBatchFailure(ctx context.Context, event, step, base string, err error) (int, error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "jobs.archiveTableBatch"),
		slog.String(logging.FieldFailureStep, step),
		slog.String("table", base),
	)
	return 0, err
}

// archiveOldRows archives every old row of base, batch by batch, and returns how
// many it moved: a single batch a run falls behind any table that gains more.
func archiveOldRows(ctx context.Context, db dbpkg.Pool, base, archive string, cutoff time.Time) (int, error) {
	total := 0
	for {
		archived, err := archiveTableBatch(ctx, db, base, archive, cutoff)
		total += archived
		if err != nil || archived < archivalBatchSize {
			return total, err
		}
	}
}

// archiveTableBatch copies one batch of old rows from base to base_archive then deletes them.
// Bug fix (bug 22): the ID selection, archive INSERT, and source DELETE all run in a single
// atomic transaction with FOR UPDATE SKIP LOCKED to prevent a TOCTOU race where rows
// updated between the former autocommit SELECT and the delete transaction were erroneously
// deleted as if they were old.
func archiveTableBatch(
	ctx context.Context,
	db dbpkg.Pool,
	base, archiveTable string,
	cutoff time.Time,
) (int, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return archiveBatchFailure(ctx, "job.archival.begin_failed", "begin", base, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Select IDs within the transaction with FOR UPDATE SKIP LOCKED so:
	// 1. The lock prevents any concurrent writer from updating these rows before we delete.
	// 2. SKIP LOCKED lets a concurrent archival job pick non-overlapping IDs.
	idRows, err := tx.Query(
		ctx,
		`SELECT id FROM `+quoteTable(base)+` WHERE created_at < $1 ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED`,
		cutoff, archivalBatchSize,
	)
	if err != nil {
		return archiveBatchFailure(ctx, "job.archival.select_ids_failed", "select_ids", base, err)
	}
	var ids []string
	for idRows.Next() {
		var id string
		if err := idRows.Scan(&id); err != nil {
			idRows.Close()
			return archiveBatchFailure(ctx, "job.archival.scan_id_failed", "scan_id", base, err)
		}
		ids = append(ids, id)
	}
	idRows.Close()
	if err := idRows.Err(); err != nil {
		return archiveBatchFailure(ctx, "job.archival.rows_failed", "rows_err", base, err)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	// INSERT INTO archive SELECT * FROM base WHERE id = ANY($1).
	// ON CONFLICT DO NOTHING: if two archival jobs ever overlap on the same ids,
	// the duplicate insert is silently ignored rather than aborting the tx.
	_, err = tx.Exec(
		ctx,
		`INSERT INTO `+quoteTable(archiveTable)+` SELECT * FROM `+quoteTable(base)+` WHERE id = ANY($1) ON CONFLICT DO NOTHING`,
		ids,
	)
	if err != nil {
		return archiveBatchFailure(ctx, "job.archival.insert_failed", "insert_archive", base, err)
	}
	_, err = tx.Exec(ctx, `DELETE FROM `+quoteTable(base)+` WHERE id = ANY($1)`, ids)
	if err != nil {
		return archiveBatchFailure(ctx, "job.archival.delete_failed", "delete_source", base, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return archiveBatchFailure(ctx, "job.archival.commit_failed", "commit", base, err)
	}
	return len(ids), nil
}

func quoteTable(name string) string {
	// name is already validated by archivalSafeTableName
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
