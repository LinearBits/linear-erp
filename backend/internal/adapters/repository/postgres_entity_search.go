package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	sqlSearchWithTotal  = `SELECT row_to_json(t), (SELECT count(*) FROM %s WHERE %s) FROM (SELECT %s FROM %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d) t`
	sqlSearchNoTotal    = `SELECT row_to_json(t) FROM (SELECT %s FROM %s WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d) t`
	sqlSearchCountTotal = `SELECT count(*) FROM %s WHERE %s`
)

func (r *PostgresEntityRepository) Search(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit int32,
) ([]map[string]any, error) {
	return r.SearchFiltered(ctx, entity, query, searchFields, nil, limit)
}

// SearchFiltered is Search with additional WHERE filters (e.g. per-user
// data-scope restrictions) enforced in the query rather than post-filtered.
func (r *PostgresEntityRepository) SearchFiltered(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	filters map[string]any,
	limit int32,
) ([]map[string]any, error) {
	defer TrackQuery(ctx, "Search", entity, time.Now(), "postgres_entity_search.Search")()
	ctx = r.readCtx(ctx)

	// Search is a read: use the same read-scope rules as List, not write-scope.
	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return nil, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	whereSQL, args, err := r.buildWhereWithSearch(ctx, entity, table, filters, query, searchFields, 1)
	if err != nil {
		return nil, err
	}
	dataArgs := append(args, limit)

	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL(
		"SELECT row_to_json(t) FROM (SELECT %s FROM %s %s ORDER BY %s LIMIT $%s) t",
		pgkit.LiteralSQL(strings.Join(cols, ", ")), tbl, pgkit.LiteralSQL(whereSQL), pgkit.LiteralSQL(searchOrderBy(cols)), pgkit.LiteralSQL(strconv.Itoa(len(dataArgs))),
	).SQL()
	rows, err := r.querier(ctx).Query(ctx, sql, dataArgs...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.search.query_failed", "repository.PostgresEntityRepository.SearchFiltered", "query", "entity", normalizeEntityKey(entity), err)
		return nil, err
	}
	defer rows.Close()

	var out []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logEntityAttrFailure(ctx, "db.entity.search.scan_failed", "repository.PostgresEntityRepository.SearchFiltered", "scan", "entity", normalizeEntityKey(entity), err)
			return nil, err
		}
		item := map[string]any{}
		if err := json.Unmarshal(raw, &item); err != nil {
			logEntityAttrFailure(ctx, "db.entity.search.unmarshal_failed", "repository.PostgresEntityRepository.SearchFiltered", "unmarshal", "entity", normalizeEntityKey(entity), err)
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, "db.entity.search.rows_err", "repository.PostgresEntityRepository.SearchFiltered", "rows_err", "entity", normalizeEntityKey(entity), err)
		return nil, err
	}
	return out, nil
}

// SearchPage performs search with offset pagination and exact total count.
func (r *PostgresEntityRepository) SearchPage(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return r.SearchPageFiltered(ctx, entity, query, searchFields, nil, limit, offset)
}

// SearchPageFiltered is SearchPage with additional WHERE filters (e.g. per-user
// data-scope restrictions such as created_by/company_id) folded into the query
// so row-level access control is enforced in the database, not post-filtered.
func (r *PostgresEntityRepository) SearchPageFiltered(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	defer TrackQuery(ctx, "SearchPage", entity, time.Now(), "postgres_entity_search.SearchPage")()
	ctx = r.readCtx(ctx)
	table, whereSQL, whereArgs, limit, offset, err := r.searchPageQueryParts(
		ctx,
		entity,
		query,
		searchFields,
		filters,
		limit,
		offset,
	)
	if err != nil {
		return nil, 0, err
	}
	q := r.querier(ctx)
	dataArgs := append(append([]any{}, whereArgs...), limit, offset)
	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return nil, 0, err
	}
	dataSQL := fmt.Sprintf(sqlSearchWithTotal, table, whereSQL, strings.Join(cols, ", "), table, whereSQL, searchOrderBy(cols), len(dataArgs)-1, len(dataArgs))
	rows, err := q.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]map[string]any, 0, initialResultCapacity(limit))
	var total int64
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw, &total); err != nil {
			return nil, 0, err
		}
		item := map[string]any{}
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) == 0 && offset > 0 {
		if err := q.QueryRow(ctx, fmt.Sprintf(sqlSearchCountTotal, table, whereSQL), whereArgs...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

// SearchPageData performs search pagination without computing total count.
func (r *PostgresEntityRepository) SearchPageData(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, error) {
	defer TrackQuery(ctx, "SearchPageData", entity, time.Now(), "postgres_entity_search.SearchPageData")()
	ctx = r.readCtx(ctx)
	table, whereSQL, whereArgs, limit, offset, err := r.searchPageQueryParts(
		ctx,
		entity,
		query,
		searchFields,
		nil,
		limit,
		offset,
	)
	if err != nil {
		return nil, err
	}
	q := r.querier(ctx)
	dataArgs := append([]any{}, whereArgs...)
	dataArgs = append(dataArgs, limit, offset)
	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	dataSQL := fmt.Sprintf(sqlSearchNoTotal, strings.Join(cols, ", "), table, whereSQL, searchOrderBy(cols), len(dataArgs)-1, len(dataArgs))
	rows, err := q.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.search_page.query_failed", "repository.PostgresEntityRepository.SearchPageData", "query", "entity", normalizeEntityKey(entity), err)
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0, initialResultCapacity(limit))
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logEntityAttrFailure(ctx, "db.entity.search_page.scan_failed", "repository.PostgresEntityRepository.SearchPageData", "scan", "entity", normalizeEntityKey(entity), err)
			return nil, err
		}
		item := map[string]any{}
		if err := json.Unmarshal(raw, &item); err != nil {
			logEntityAttrFailure(ctx, "db.entity.search_page.unmarshal_failed", "repository.PostgresEntityRepository.SearchPageData", "unmarshal", "entity", normalizeEntityKey(entity), err)
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, "db.entity.search_page.rows_err", "repository.PostgresEntityRepository.SearchPageData", "rows_err", "entity", normalizeEntityKey(entity), err)
		return nil, err
	}
	return out, nil
}

// SearchCount returns exact total count for SearchPage filters.
func (r *PostgresEntityRepository) SearchCount(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
) (int64, error) {
	defer TrackQuery(ctx, "SearchCount", entity, time.Now(), "postgres_entity_search.SearchCount")()
	ctx = r.readCtx(ctx)
	table, whereSQL, whereArgs, _, _, err := r.searchPageQueryParts(ctx, entity, query, searchFields, nil, 50, 0)
	if err != nil {
		return 0, err
	}
	var total int64
	if err := r.querier(ctx).QueryRow(ctx, fmt.Sprintf(sqlSearchCountTotal, table, whereSQL), whereArgs...).Scan(&total); err != nil {
		logEntityAttrFailure(ctx, "db.entity.search_count.failed", "repository.PostgresEntityRepository.SearchCount", "count", "entity", normalizeEntityKey(entity), err)
		return 0, err
	}
	return total, nil
}

func (r *PostgresEntityRepository) buildWhereWithSearch(
	ctx context.Context,
	entity string,
	table string,
	filters map[string]any,
	query string,
	searchFields []string,
	baseIdx int,
) (string, []any, error) {
	whereSQL, args, err := r.compileEntityFilterQuery(ctx, entity, filters, baseIdx)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(query) == "" {
		return whereSQL, args, nil
	}
	extra, args, err := buildTextSearch(ctx, r, table, query, searchFields, baseIdx, args)
	if err != nil {
		return "", nil, err
	}
	return whereSQL + extra, args, nil
}

// buildWhereWithSearchAndAdvanced extends buildWhereWithSearch with additional
// SQL fragments derived from the AdvancedQuery map (custom_rules, facets, autocomplete_filters).
func (r *PostgresEntityRepository) buildWhereWithSearchAndAdvanced(
	ctx context.Context,
	entity string,
	table string,
	filters map[string]any,
	query string,
	searchFields []string,
	advQuery map[string]any,
	baseIdx int,
) (string, []any, error) {
	whereSQL, args, err := r.buildWhereWithSearch(ctx, entity, table, filters, query, searchFields, baseIdx)
	if err != nil {
		return "", nil, err
	}
	if len(advQuery) == 0 {
		return whereSQL, args, nil
	}
	extra, args, err := buildAdvancedQuerySQL(ctx, r, table, advQuery, baseIdx, args)
	if err != nil {
		return "", nil, err
	}
	return whereSQL + extra, args, nil
}

func (r *PostgresEntityRepository) searchPageQueryParts(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	filters map[string]any,
	limit, offset int32,
) (string, string, []any, int32, int32, error) {
	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return "", "", nil, 0, 0, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return "", "", nil, 0, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	whereSQLWithPrefix, whereArgs, err := r.buildWhereWithSearch(ctx, entity, table, filters, query, searchFields, 1)
	if err != nil {
		return "", "", nil, 0, 0, err
	}
	return table, strings.TrimPrefix(whereSQLWithPrefix, "WHERE "), whereArgs, limit, offset, nil
}
