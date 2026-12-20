package jobs

import (
	"context"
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

const archivalBatchSize = 1000

// ArchivalConfig configures the data archival job. When ArchivalEnabled is false,
// the job only runs a no-op and records health (see docs/archival.md for strategy).
type ArchivalConfig struct {
	Enabled       bool
	Interval      time.Duration
	RetentionDays int      // copy/delete rows older than this many days (0 = use default 365)
	Tables        []string // base table names to archive (e.g. "audit_logs"); archive table must exist as table_archive
}

// StartArchivalJob runs a periodic archival job. When enabled, it copies rows older
// than RetentionDays from configured tables to *_archive tables, then deletes them.
// See backend/docs/archival.md.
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

	runOnce := func() {
		runID := uuid.New().String()
		log := logging.L(ctx).With("run_id", runID, "job", "archival")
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
		hadFailures := false
		ran, lockErr := withJobLock(runCtx, db, "archival", advisoryLockKeyArchival, func(lockCtx context.Context) {
			hadFailures = runArchivalPass(lockCtx, db, cfg, log)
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
			slog.Bool("had_failures", hadFailures),
		)
		// A per-table failure fails the run, so readiness probes reflect partial
		// archival failures rather than reporting healthy.
		if health != nil {
			if hadFailures {
				health.RecordFailure("archival")
			} else {
				health.RecordSuccess("archival")
			}
		}
	}

	recoverTick(ctx, "job.archival.tick", runOnce)
	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(
				ctx, slog.LevelInfo, "job.archival.stopped",
				slog.String("job_key", "archival"),
			)
			return
		case <-ticker.C:
			recoverTick(ctx, "job.archival.tick", runOnce)
		}
	}
}

// runArchivalPass performs one archival run. When Enabled is false, it no-ops.
// When enabled, for each configured table it copies rows older than retention to
// table_archive (if that table exists) then deletes them in batches.
// Returns true if any per-table error was encountered so the caller can suppress
// the health RecordSuccess (false = clean run, true = at least one failure).
func runArchivalPass(ctx context.Context, db dbpkg.Pool, cfg ArchivalConfig, log *slog.Logger) (hadFailures bool) {
	if !cfg.Enabled {
		logging.InfraEvent(
			ctx, slog.LevelDebug, "job.archival.skipped_disabled",
			slog.String("job_key", "archival"),
		)
		return false
	}
	if len(cfg.Tables) == 0 {
		logging.InfraEvent(
			ctx, slog.LevelDebug, "job.archival.skipped_no_tables",
			slog.String("job_key", "archival"),
		)
		return false
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -cfg.RetentionDays)
	for _, base := range cfg.Tables {
		base = strings.TrimSpace(base)
		if base == "" || !archivalSafeTableName.MatchString(base) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.archival.invalid_table",
				slog.String("job_key", "archival"),
				slog.String("table", base),
			)
			hadFailures = true
			continue
		}
		archiveTable := base + "_archive"
		if !archivalSafeTableName.MatchString(archiveTable) {
			continue
		}
		// Check archive table exists
		var exists bool
		err := db.QueryRow(
			ctx,
			`SELECT to_regclass(quote_ident($1)) IS NOT NULL`,
			archiveTable,
		).Scan(&exists)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.archival.check_table_failed",
				slog.String("job_key", "archival"),
				slog.String("base", base),
				logging.ErrorAttr(err),
			)
			hadFailures = true
			continue
		}
		if !exists {
			logging.InfraEvent(
				ctx, slog.LevelDebug, "job.archival.skip_no_archive_table",
				slog.String("job_key", "archival"),
				slog.String("base", base),
			)
			continue
		}
		archived, err := archiveOldRows(ctx, db, base, archiveTable, cutoff)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.archival.table_failed",
				slog.String("job_key", "archival"),
				slog.String("table", base),
				logging.ErrorAttr(err),
			)
			observability.RecordBackgroundJobFailure("archival")
			hadFailures = true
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
	return hadFailures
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
