package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
)

func logRetentionWarn(ctx context.Context, event string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		slog.String("job_key", "retention"),
		logging.ErrorAttr(err),
	)
}

// retentionDeleteBatchSize bounds each maintenance DELETE statement so large
// backlogs reclaim space incrementally without long locks or WAL spikes.
const retentionDeleteBatchSize = 1000

func execBatchedDelete(ctx context.Context, db dbpkg.Pool, target, whereClause string, args ...any) (int64, error) {
	q := pgkit.FormatSQL(
		"DELETE FROM %[1]s WHERE ctid IN (SELECT ctid FROM %[1]s WHERE %[2]s LIMIT $%[3]s)",
		pgkit.LiteralSQL(target), pgkit.LiteralSQL(whereClause), pgkit.LiteralSQL(strconv.Itoa(len(args)+1)),
	).SQL()
	batchArgs := append(append([]any(nil), args...), retentionDeleteBatchSize)
	var total int64
	for {
		tag, err := db.Exec(ctx, q, batchArgs...)
		if err != nil {
			return total, err
		}
		deleted := tag.RowsAffected()
		total += deleted
		if deleted < retentionDeleteBatchSize {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}

// drainAuditRows calls an audit maintenance function of the database (see
// 20261222210300_erp_audit_append_only_archive.sql) batch by batch until one
// comes back short, and returns how many rows it covered. The server's own
// roles cannot delete audit rows, so this is the only way they leave.
func drainAuditRows(ctx context.Context, db dbpkg.Pool, call string, days int) (int64, error) {
	var total int64
	for {
		var n int64
		if err := db.QueryRow(ctx, call, days, retentionDeleteBatchSize).Scan(&n); err != nil {
			return total, err
		}
		total += n
		if n < retentionDeleteBatchSize {
			return total, nil
		}
	}
}

// purgeOldAuditLogs deletes the audit entries, archived ones included, past the
// period their workspace chose, or past retentionDays where it chose none. The
// database keeps every entry a year whatever either says.
func purgeOldAuditLogs(ctx context.Context, db dbpkg.Pool, retentionDays int) error {
	deleted, err := drainAuditRows(ctx, db, `SELECT purge_audit_logs($1, $2)`, retentionDays)
	if err != nil {
		logRetentionWarn(ctx, "job.retention.audit_purge_failed", err)
		observability.RecordBackgroundJobFailure("retention_audit")
		return err
	}
	if deleted > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.audit_purged",
			slog.String("job_key", "retention"),
			slog.Int64("deleted", deleted),
			slog.Int("default_retention_days", retentionDays),
		)
	}
	return nil
}

// purgeOldSoftDeletes permanently removes rows that were soft-deleted
// (deleted_at IS NOT NULL) more than retentionDays ago. Runs on tables that have
// a deleted_at column to prevent unbounded growth and query slowdown.
//
// Retention is INTENTIONALLY GLOBAL, not per-tenant/company. The purge window is
// driven by a single platform-wide config value (cfg.SoftDeleteRetentionDays);
// there is no per-tenant or per-company retention policy in the data model.
// Soft-deleted rows older than the cutoff are reclaimed regardless of which
// tenant/company they belong to, so the per-table DELETE deliberately does not
// add a tenant_id/company_id predicate. Tenant scoping is enforced on live
// (non-soft-deleted) data at the query layer; this maintenance job only reclaims
// rows that have already been logically deleted everywhere.
//
// Each table's purge emits a structured "job.retention.soft_delete_table_purged"
// event with the table name and delete count for auditability.
//
// If per-tenant retention ever becomes a product requirement, introduce an
// explicit retention-policy table keyed by tenant/company and join/scope the
// DELETE below accordingly.
//
// Only ERP tables are purged: the ERP shares Pad's database, and Pad's
// soft-deleted rows are Pad's to keep. A table that
// decoupled cross-suite keys reference (internal/platform/refguard) is purged
// row by row through the guard, since the database no longer refuses deleting
// a row another suite still points at.
func qualifiedTable(schema, table string) string {
	if schema != "" && safeTableName.MatchString(schema) {
		return `"` + schema + `"."` + table + `"`
	}
	return `"` + table + `"`
}

func purgeOldSoftDeletes(ctx context.Context, db dbpkg.Pool, retentionDays int, log *slog.Logger) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	rows, err := db.Query(ctx, `
		SELECT c.table_schema, c.table_name
		FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.column_name = 'deleted_at'
		  AND t.table_type = 'BASE TABLE'
		  AND c.table_schema = ANY (current_schemas(false))
		ORDER BY c.table_schema, c.table_name`)
	if err != nil {
		logRetentionWarn(ctx, "job.retention.soft_delete_list_failed", err)
		return err
	}
	defer rows.Close()

	type softDeleteTable struct{ schema, table string }
	var (
		tables    []softDeleteTable
		total     int64
		purgeErrs []error
	)
	for rows.Next() {
		var schema, table string
		if err := rows.Scan(&schema, &table); err != nil {
			logRetentionWarn(ctx, "job.retention.soft_delete_scan_failed", err)
			purgeErrs = append(purgeErrs, fmt.Errorf("scan soft-delete table: %w", err))
			continue
		}
		if !safeTableName.MatchString(table) || (schema != "" && !safeTableName.MatchString(schema)) {
			continue
		}
		tables = append(tables, softDeleteTable{schema: schema, table: table})
	}
	if err := rows.Err(); err != nil {
		logRetentionWarn(ctx, "job.retention.soft_delete_iteration_failed", err)
		purgeErrs = append(purgeErrs, fmt.Errorf("iterate soft-delete tables: %w", err))
	}
	// Release the information_schema cursor before running per-table statements
	// so we never hold two pool connections (or deadlock on a 1-conn pool).
	rows.Close()

	for _, entry := range tables {
		schema, table := entry.schema, entry.table
		if erp, err := softDeletePurgeable(table); err != nil {
			logRetentionWarn(ctx, "job.retention.soft_delete_ownership_failed", err)
			return errors.Join(append(purgeErrs, fmt.Errorf("resolve ERP table ownership: %w", err))...)
		} else if !erp {
			continue
		}
		guarded, err := refguard.Default().GuardsDeletes(ctx, table)
		if err != nil {
			purgeErrs = append(purgeErrs, fmt.Errorf("read decoupled keys referencing %s.%s: %w", schema, table, err))
			continue
		}
		target := qualifiedTable(schema, table)
		if guarded {
			deleted, deferred, rowErr := purgeSoftDeletedGuarded(ctx, db, table, target, cutoff)
			total += deleted
			level := slog.LevelInfo
			if deferred > 0 {
				level = slog.LevelWarn
			}
			if deleted > 0 || deferred > 0 {
				logging.InfraEvent(
					ctx, level, "job.retention.soft_delete_table_guarded",
					slog.String("job_key", "retention"),
					slog.String("table", table),
					slog.Int64("deleted", deleted),
					slog.Int64("still_referenced", deferred),
				)
			}
			if rowErr != nil {
				purgeErrs = append(purgeErrs, fmt.Errorf("purge soft-deleted rows from %s.%s through decoupled keys: %w", schema, table, rowErr))
			}
			continue
		}
		deleted, err := execBatchedDelete(ctx, db, target, "deleted_at IS NOT NULL AND deleted_at < $1", cutoff)
		if err != nil {
			total += deleted
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				// One row another table still points at fails the whole
				// statement, every night, for every other row of the table.
				// Those rows are purged one at a time instead; only the
				// referenced ones stay, and they are counted.
				rowDeleted, deferred, rowErr := purgeSoftDeletedRowByRowQualified(ctx, db, target, cutoff)
				total += rowDeleted
				level := slog.LevelInfo
				if deferred > 0 {
					level = slog.LevelWarn
				}
				logging.InfraEvent(
					ctx, level, "job.retention.soft_delete_table_deferred",
					slog.String("job_key", "retention"),
					slog.String("table", table),
					slog.String("constraint", pgErr.ConstraintName),
					slog.Int64("deleted", rowDeleted),
					slog.Int64("still_referenced", deferred),
				)
				if rowErr != nil {
					purgeErrs = append(purgeErrs, fmt.Errorf("purge soft-deleted rows from %s.%s one by one: %w", schema, table, rowErr))
				}
				continue
			}
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.retention.soft_delete_table_failed",
				slog.String("job_key", "retention"),
				slog.String("table", table),
				logging.ErrorAttr(err),
			)
			purgeErrs = append(purgeErrs, fmt.Errorf("purge soft-deleted rows from %s.%s: %w", schema, table, err))
			continue
		}
		if deleted > 0 {
			total += deleted
			logging.InfraEvent(
				ctx, slog.LevelInfo, "job.retention.soft_delete_table_purged",
				slog.String("job_key", "retention"),
				slog.String("table", table),
				slog.Int64("deleted", deleted),
			)
		}
	}
	if total > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.soft_delete_complete",
			slog.String("job_key", "retention"),
			slog.Int64("total_deleted", total),
			slog.String("cutoff", cutoff.Format(time.DateOnly)),
		)
	}
	return errors.Join(purgeErrs...)
}

var (
	erpTablesOnce sync.Once
	erpTables     ownership.Map
	erpTablesErr  error
)

// ownedByERP reports whether table belongs to an ERP suite (the ownership map
// every suite schema move and key decoupling reads).
func ownedByERP(table string) (bool, error) {
	erpTablesOnce.Do(func() { erpTables, erpTablesErr = ownership.Build(pluginkit.All()) })
	if erpTablesErr != nil {
		return false, erpTablesErr
	}
	_, ok := erpTables[strings.ToLower(table)]
	return ok, nil
}

// softDeletePurgeable decides which tables the soft-delete purge may touch. The
// audit log has a deleted_at column and its own retention.
var softDeletePurgeable = func(table string) (bool, error) {
	if table == auditLogTable || table == auditLogTable+archiveSuffix {
		return false, nil
	}
	return ownedByERP(table)
}

// purgeSoftDeletedGuarded deletes the soft-deleted rows of table older than
// cutoff one transaction per row, each after refguard has applied the
// decoupled keys that reference it: a row still referenced (NO ACTION,
// RESTRICT) stays and is counted, SET NULL and CASCADE keys act as the
// database's would. A key the database still enforces counts the same way.
func purgeSoftDeletedGuarded(ctx context.Context, db dbpkg.Pool, table, target string, cutoff time.Time) (deleted, deferred int64, err error) {
	rows, err := db.Query(ctx,
		`SELECT id::text FROM `+target+` WHERE deleted_at IS NOT NULL AND deleted_at < $1 LIMIT $2`,
		cutoff, softDeleteRowFallbackLimit)
	if err != nil {
		return 0, 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			rows.Close()
			return 0, 0, scanErr
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, id := range ids {
		n, referenced, rowErr := purgeOneGuarded(ctx, db, table, target, id, cutoff)
		if rowErr != nil {
			return deleted, deferred, rowErr
		}
		if referenced {
			deferred++
		}
		deleted += n
	}
	return deleted, deferred, nil
}

func purgeOneGuarded(ctx context.Context, db dbpkg.Pool, table, target, id string, cutoff time.Time) (int64, bool, error) {
	// READ COMMITTED: once the guard holds the row's lock, every check and the
	// delete read what writers have committed, as the database's own key check
	// would (the pool's default REPEATABLE READ snapshot predates the lock).
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	// The row may have been restored or purged since it was listed: lock it
	// as still purgeable before the guard clears or deletes what references it.
	var one int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM `+target+` WHERE id = $1 AND deleted_at IS NOT NULL AND deleted_at < $2 FOR UPDATE`,
		id, cutoff).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if err := refguard.Default().BeforeHardDelete(ctx, tx, table, id); err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code == apperr.CodeConflict {
			return 0, true, nil
		}
		return 0, false, err
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM `+target+` WHERE id = $1 AND deleted_at IS NOT NULL AND deleted_at < $2`, id, cutoff)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, true, nil
		}
		return 0, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, err
	}
	return tag.RowsAffected(), false, nil
}

// softDeleteRowFallbackLimit bounds one night's row-by-row purge of a table.
const softDeleteRowFallbackLimit = 5000

// purgeSoftDeletedRowByRow deletes the soft-deleted rows of table older than
// cutoff one statement per row, so a row that is still referenced (foreign key,
// SQLSTATE 23503) only keeps itself. It returns how many rows were deleted and
// how many stay because something references them. Rows are addressed by ctid:
// every table has one, whatever its key.
func purgeSoftDeletedRowByRow(ctx context.Context, db dbpkg.Pool, table string, cutoff time.Time) (deleted, deferred int64, err error) {
	return purgeSoftDeletedRowByRowQualified(ctx, db, `"`+table+`"`, cutoff)
}

func purgeSoftDeletedRowByRowQualified(ctx context.Context, db dbpkg.Pool, target string, cutoff time.Time) (deleted, deferred int64, err error) {
	rows, err := db.Query(ctx,
		`SELECT ctid::text FROM `+target+` WHERE deleted_at IS NOT NULL AND deleted_at < $1 LIMIT $2`,
		cutoff, softDeleteRowFallbackLimit)
	if err != nil {
		return 0, 0, err
	}
	var ctids []string
	for rows.Next() {
		var ctid string
		if scanErr := rows.Scan(&ctid); scanErr != nil {
			rows.Close()
			return 0, 0, scanErr
		}
		ctids = append(ctids, ctid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, ctid := range ctids {
		// The predicate is repeated: a ctid can be reused by another row
		// between the read and the delete.
		tag, execErr := db.Exec(ctx,
			`DELETE FROM `+target+` WHERE ctid = $1::tid AND deleted_at IS NOT NULL AND deleted_at < $2`, ctid, cutoff)
		if execErr != nil {
			var pgErr *pgconn.PgError
			if errors.As(execErr, &pgErr) && pgErr.Code == "23503" {
				deferred++
				continue
			}
			return deleted, deferred, execErr
		}
		deleted += tag.RowsAffected()
	}
	return deleted, deferred, nil
}

// purgeExpiredDocumentLocks deletes edit locks that lapsed more than a day ago.
func purgeExpiredDocumentLocks(ctx context.Context, db dbpkg.Pool) error {
	deleted, err := execBatchedDelete(ctx, db, "document_locks", "expires_at < now() - interval '1 day'")
	if err != nil {
		logRetentionWarn(ctx, "job.retention.document_lock_purge_failed", err)
		observability.RecordBackgroundJobFailure("retention_document_locks")
		return err
	}
	if deleted > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.document_locks_purged",
			slog.String("job_key", "retention"),
			slog.Int64("deleted", deleted),
		)
	}
	return nil
}

// purgeProcessedStripeEvents deletes handled Stripe webhook events after 90
// days; Stripe stops redelivering an event long before that.
func purgeProcessedStripeEvents(ctx context.Context, db dbpkg.Pool) error {
	deleted, err := execBatchedDelete(ctx, db, "stripe_webhook_events", "source = 'erp' AND processed AND received_at < now() - interval '90 days'")
	if err != nil {
		logRetentionWarn(ctx, "job.retention.stripe_event_purge_failed", err)
		observability.RecordBackgroundJobFailure("retention_stripe_events")
		return err
	}
	if deleted > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.stripe_events_purged",
			slog.String("job_key", "retention"),
			slog.Int64("deleted", deleted),
		)
	}
	return nil
}

// purgeExpiredIdempotencyKeys deletes the stored responses of keyed writes that
// no longer replay. The middleware ignores them already; they hold response
// bodies, so they do not stay.
func purgeExpiredIdempotencyKeys(ctx context.Context, db dbpkg.Pool) error {
	deleted, err := execBatchedDelete(ctx, db, "http_idempotency_keys", "expires_at < now()")
	if err != nil {
		logRetentionWarn(ctx, "job.retention.idempotency_key_purge_failed", err)
		observability.RecordBackgroundJobFailure("retention_idempotency_keys")
		return err
	}
	if deleted > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.retention.idempotency_keys_purged",
			slog.String("job_key", "retention"),
			slog.Int64("deleted", deleted),
		)
	}
	return nil
}

// purgeOldJobRuns deletes the record of runs nobody looks back at.
func purgeOldJobRuns(ctx context.Context, db dbpkg.Pool) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -jobRunRetentionDays)
	if _, err := execBatchedDelete(ctx, db, "job_runs", "started_at < $1", cutoff); err != nil {
		logRetentionWarn(ctx, "job.retention.job_run_purge_failed", err)
		observability.RecordBackgroundJobFailure("retention_job_runs")
		return err
	}
	return nil
}
