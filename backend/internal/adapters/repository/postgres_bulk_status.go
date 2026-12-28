package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// BulkUpdateStatus performs a single UPDATE … WHERE id = ANY($1) for the given
// entity table, setting status and updated_at in one round-trip instead of N individual updates.
func (r *PostgresEntityRepository) BulkUpdateStatus(
	ctx context.Context,
	entity, status string,
	ids []string,
	updatedAt time.Time,
) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return 0, fmt.Errorf("bulk status update: %w", err)
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return 0, fmt.Errorf("bulk status update: %w", err)
	}
	sql := pgkit.FormatSQL(
		`UPDATE %s SET status = $1, updated_at = $2 WHERE id = ANY($3) AND deleted_at IS NULL`,
		tbl,
	).SQL()
	tag, err := r.querier(ctx).Exec(ctx, sql, status, updatedAt, ids)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "db.entity.bulk_status.failed", "postgres_bulk_status.BulkUpdateStatus", "exec", err,
		)
	}
	return tag.RowsAffected(), nil
}
