package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Count returns total rows matching filters for the entity without fetching data rows.
func (r *PostgresEntityRepository) Count(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	defer TrackQuery(ctx, "Count", entity, time.Now(), "postgres_entity_aggregate.Count")()
	ctx = r.readCtx(ctx)
	entityKey := normalizeEntityKey(entity)
	if err := validateReadScope(entityKey, tenant.FromContext(ctx)); err != nil {
		return 0, err
	}
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)

	table, err := r.resolveReadTable(entity)
	if err != nil {
		return 0, err
	}
	r.dropUnknownFilterColumns(ctx, table, filters)
	extractColumnProjection(filters)
	whereSQL, args, err := r.compileEntityFilterQuery(ctx, entity, filters, 1)
	if err != nil {
		return 0, err
	}
	var total int64
	if err := r.querier(ctx).QueryRow(ctx, "SELECT count(*) FROM "+table+" "+whereSQL, args...).Scan(&total); err != nil {
		logEntityAttrFailure(ctx, "db.entity.aggregate.count_failed", "repository.PostgresEntityRepository.Count", "query", "entity", entityKey, err)
		return 0, err
	}
	return total, nil
}

// Sum returns COALESCE(SUM(column),0) for the entity with filters (tenant-scoped).
func (r *PostgresEntityRepository) Sum(
	ctx context.Context,
	entity string,
	column string,
	filters map[string]any,
) (float64, error) {
	defer TrackQuery(ctx, "Sum", entity, time.Now(), "postgres_entity_aggregate.Sum")()
	ctx = r.readCtx(ctx)
	sql, args, err := r.prepareSum(ctx, entity, column, filters)
	if err != nil {
		return 0, err
	}
	return scanSum(ctx, entity, r.querier(ctx).QueryRow(ctx, sql, args...))
}

// prepareSum is the statement Sum totals column with.
func (r *PostgresEntityRepository) prepareSum(ctx context.Context, entity, column string, filters map[string]any) (string, []any, error) {
	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return "", nil, err
	}
	if !safeColumn.MatchString(column) {
		return "", nil, fmt.Errorf("unsafe sum column: %s", column)
	}
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)
	filters = entitypolicy.ApplyDefaultArchivedFilter(entity, filters)
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return "", nil, err
	}
	r.dropUnknownFilterColumns(ctx, table, filters)
	if err := r.readCustomFilters(ctx, entity, filters); err != nil {
		return "", nil, err
	}
	whereSQL, args, err := buildWhereClauseForEntity(entity, filters, 1)
	if err != nil {
		return "", nil, err
	}
	colIdent, err := pgkit.Ident(column)
	if err != nil {
		return "", nil, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return "", nil, err
	}
	return pgkit.FormatSQL("SELECT COALESCE(SUM(%s),0) FROM %s %s", colIdent, tbl, pgkit.LiteralSQL(whereSQL)).SQL(), args, nil
}

func scanSum(ctx context.Context, entity string, row pgx.Row) (float64, error) {
	var v float64
	if err := row.Scan(&v); err != nil {
		logEntityAttrFailure(ctx, "db.entity.aggregate.sum_failed", "repository.PostgresEntityRepository.Sum", "query", "entity", normalizeEntityKey(entity), err)
		return 0, err
	}
	return v, nil
}

// MaxUpdatedAt returns the latest updated_at for the entity with the given filters (for ETag/version).
func (r *PostgresEntityRepository) MaxUpdatedAt(
	ctx context.Context,
	entity string,
	filters map[string]any,
) (*time.Time, error) {
	defer TrackQuery(ctx, "MaxUpdatedAt", entity, time.Now(), "postgres_entity_aggregate.MaxUpdatedAt")()
	ctx = r.readCtx(ctx)
	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return nil, err
	}
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)
	filters = entitypolicy.ApplyDefaultArchivedFilter(entity, filters)
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return nil, err
	}
	// A table without the column has no version to report (the caller then
	// sends no ETag); asking anyway failed, and was logged as an error, on
	// every list of such an entity.
	if exists, known := r.columnExists(ctx, table, "updated_at"); known && !exists {
		return nil, nil
	}
	r.dropUnknownFilterColumns(ctx, table, filters)
	if err := r.readCustomFilters(ctx, entity, filters); err != nil {
		return nil, err
	}
	whereSQL, args, err := buildWhereClauseForEntity(entity, filters, 1)
	if err != nil {
		return nil, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL("SELECT max(updated_at) FROM %s %s", tbl, pgkit.LiteralSQL(whereSQL)).SQL()
	var t *time.Time
	if err := r.querier(ctx).QueryRow(ctx, sql, args...).Scan(&t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		logEntityAttrFailure(ctx, "db.entity.aggregate.max_updated_at_failed", "repository.PostgresEntityRepository.MaxUpdatedAt", "query", "entity", normalizeEntityKey(entity), err)
		return nil, err
	}
	return t, nil
}
