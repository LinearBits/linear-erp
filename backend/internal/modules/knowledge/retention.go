package knowledge

import (
	"context"
	"log/slog"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const documentPurgeBatchSize = 1000

// PurgeDeletedDocuments hard-deletes documents (and their versions) that were
// soft-deleted more than retentionDays ago, in bounded batches. Live documents
// are never purged even when owner_id is NULL.
func PurgeDeletedDocuments(ctx context.Context, db dbpkg.Pool, retentionDays int) error {
	if db == nil {
		return nil
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	var total int64
	for {
		rows, err := db.Query(ctx,
			`SELECT id FROM documents WHERE deleted_at IS NOT NULL AND deleted_at < $1 LIMIT $2`,
			cutoff, documentPurgeBatchSize)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.soft_deleted_files_failed",
				slog.String("job_key", "retention"), logging.ErrorAttr(err))
			observability.RecordBackgroundJobFailure("retention_files")
			return err
		}
		var docIDs []string
		for rows.Next() {
			var id string
			if scanErr := rows.Scan(&id); scanErr != nil {
				rows.Close()
				logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.soft_deleted_files_failed",
					slog.String("job_key", "retention"), logging.ErrorAttr(scanErr))
				observability.RecordBackgroundJobFailure("retention_files")
				return scanErr
			}
			docIDs = append(docIDs, id)
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.soft_deleted_files_failed",
				slog.String("job_key", "retention"), logging.ErrorAttr(rowsErr))
			observability.RecordBackgroundJobFailure("retention_files")
			return rowsErr
		}
		if len(docIDs) == 0 {
			break
		}
		if _, err := db.Exec(ctx, `DELETE FROM document_versions WHERE document_id = ANY($1)`, docIDs); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.soft_deleted_versions_failed",
				slog.String("job_key", "retention"), logging.ErrorAttr(err))
			observability.RecordBackgroundJobFailure("retention_files")
			return err
		}
		tag, err := db.Exec(ctx,
			`DELETE FROM documents WHERE id = ANY($1) AND deleted_at IS NOT NULL AND deleted_at < $2`,
			docIDs, cutoff)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.soft_deleted_files_failed",
				slog.String("job_key", "retention"), logging.ErrorAttr(err))
			observability.RecordBackgroundJobFailure("retention_files")
			return err
		}
		total += tag.RowsAffected()
		if len(docIDs) < documentPurgeBatchSize {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if total > 0 {
		logging.InfraEvent(ctx, slog.LevelInfo, "job.retention.soft_deleted_files_purged",
			slog.String("job_key", "retention"),
			slog.Int64("deleted", total),
			slog.String("cutoff", cutoff.Format(time.DateOnly)),
		)
	}
	return nil
}
