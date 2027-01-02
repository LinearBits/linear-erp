package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// BulkUpdateStatus performs a single UPDATE … WHERE id = ANY($3) for the given
// entity table, enforcing write scope, row policy, soft-delete guards, and tenant/company isolation.
func (r *PostgresEntityRepository) BulkUpdateStatus(
	ctx context.Context,
	entity, status string,
	ids []string,
	updatedAt time.Time,
) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return 0, err
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return 0, fmt.Errorf("bulk status update: %w", err)
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return 0, fmt.Errorf("bulk status update: %w", err)
	}
	patch := map[string]any{"status": status, "updated_at": updatedAt}
	for _, id := range ids {
		if err := r.rowPolicy().BeforeUpdate(ctx, entityKey, id, patch); err != nil {
			return 0, err
		}
	}
	where, args := appendScopedEntityWhere("id = ANY($3)", []any{status, updatedAt, ids}, entityKey, scope, true)
	sql := pgkit.FormatSQL(
		`UPDATE %s SET status = $1, updated_at = $2 WHERE %s`,
		tbl,
		pgkit.LiteralSQL(where),
	).SQL()
	tag, err := r.querier(ctx).Exec(ctx, sql, args...)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "db.entity.bulk_status.failed", "postgres_bulk_status.BulkUpdateStatus", "exec", err,
		)
	}
	return tag.RowsAffected(), nil
}
