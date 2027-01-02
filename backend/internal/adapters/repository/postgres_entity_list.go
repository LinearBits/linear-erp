package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/jackc/pgx/v5"
)

// SQL template constants for hot queries. Using single-line format ensures that
// pgx's prepared statement cache gets consistent cache keys regardless of which
// code path constructs the query.
const (
	// Scalar count avoids count(*) OVER(), which scans all matching rows before LIMIT.
	sqlListWithTotal    = `SELECT row_to_json(t), (SELECT count(*) FROM %s %s) FROM (SELECT %s FROM %s %s ORDER BY %s LIMIT $%d OFFSET $%d) t`
	sqlListWithoutTotal = `SELECT row_to_json(t) FROM (SELECT %s FROM %s %s ORDER BY %s LIMIT $%d OFFSET $%d) t`
)

const (
	defaultListSort     = "id ASC"
	defaultRevisionSort = "created_at DESC, id DESC"
)

func scanJSONRows(
	ctx context.Context,
	rows pgx.Rows,
	initialCapacity int,
	entity string,
	failureLocation string,
	eventPrefix string,
	scan func(*[]byte) error,
) ([]map[string]any, error) {
	out := make([]map[string]any, 0, initialCapacity)
	for rows.Next() {
		var raw []byte
		if err := scan(&raw); err != nil {
			logEntityAttrFailure(ctx, eventPrefix+".scan_failed", failureLocation, "scan", "entity", entity, err)
			return nil, err
		}
		var item map[string]any
		if err := json.Unmarshal(raw, &item); err != nil {
			logEntityAttrFailure(ctx, eventPrefix+".unmarshal_failed", failureLocation, "unmarshal", "entity", entity, err)
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, eventPrefix+".rows_err", failureLocation, "rows_err", "entity", entity, err)
		return nil, err
	}
	return out, nil
}

func (r *PostgresEntityRepository) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	defer TrackQuery(ctx, "List", entity, time.Now(), "postgres_entity_list.List")()
	qCtx, cancel := withListQueryTimeout(ctx)
	defer cancel()
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateReadScope(entityKey, scope); err != nil {
		return nil, 0, err
	}
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)

	return r.listInternalWithTotal(qCtx, entity, filters, limit, offset, false, false)
}

// lockedBesideReferences are records nearly every document points at. A document
// that is being written holds a key share of them for its foreign key, which FOR
// UPDATE would wait for: a till that has written its sale and waits for the
// goods, and a delivery that has the goods and wants the product's cost, would
// wait for each other. FOR NO KEY UPDATE keeps other changes out just the same.
var lockedBesideReferences = map[string]bool{
	normalizeEntityKey("Customer"):       true,
	normalizeEntityKey("Product"):        true,
	normalizeEntityKey("ProductVariant"): true,
}

// ListForUpdate is like List but appends FOR UPDATE to the SELECT so rows are
// locked when called inside a transaction. Use for stock levels and other
// read-then-write flows to prevent lost updates.
func (r *PostgresEntityRepository) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	defer TrackQuery(ctx, "ListForUpdate", entity, time.Now(), "postgres_entity_list.ListForUpdate")()

	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, 0, err
	}
	// Locked reads are scoped like any other: RLS is the backstop, not the
	// only tenant/company filter.
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)

	return r.listInternalWithTotal(ctx, entity, filters, limit, offset, true, false)
}

// entityList is a list ready to run on store.
type entityList struct {
	store *typedrepo.EntityStore
	opts  typedrepo.EntityListOptions
}

// prepareList compiles a list; filters are already scoped to the caller.
func (r *PostgresEntityRepository) prepareList(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
	forUpdate bool,
	includeTotal bool,
) (*entityList, error) {
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return nil, err
	}
	// PERF: callers that discard the total (e.g. export batch loops) can pass
	// __skip_total to avoid the correlated count(*) over the full filtered set
	// on every page — that scan is pure waste when the result is never read.
	if skip, ok := filters["__skip_total"]; ok {
		delete(filters, "__skip_total")
		if skipBool, ok := skip.(bool); ok && skipBool {
			includeTotal = false
		}
	}
	if inc, ok := filters["include_total"]; ok {
		delete(filters, "include_total")
		if incBool, ok := inc.(bool); ok && incBool {
			includeTotal = true
		}
	}
	// Exports need every stored column, including fields omitted from lists.
	fullRow, _ := filters["__full_row"].(bool)
	delete(filters, "__full_row")
	r.dropUnknownFilterColumns(ctx, table, filters)
	columnProjection := extractColumnProjection(filters)
	pg, err := normalizeOffsetPagination(limit, offset)
	if err != nil {
		return nil, err
	}
	if pagination.IsScan(ctx) {
		pg.limit = max(pg.limit, min(limit, pagination.ScanPageSize))
	}
	whereSQL, args, err := r.compileEntityFilterQuery(ctx, entity, filters, 1)
	if err != nil {
		return nil, err
	}
	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	if !fullRow {
		if forUpdate {
			cols = resolveLockedListColumns(cols, columnProjection)
		} else {
			cols = resolveListColumns(normalizeEntityKey(entity), cols, columnProjection)
		}
	}
	orderBy := defaultListSort
	if normalizeEntityKey(entity) == "entityrevisions" {
		orderBy = defaultRevisionSort
	}
	return &entityList{
		store: typedrepo.NewEntityStore(r.db, table, typedrepo.EntityScopePolicy{}),
		opts: typedrepo.EntityListOptions{
			WhereSQL:       whereSQL,
			Args:           args,
			Columns:        cols,
			OrderBy:        orderBy,
			Limit:          int(pg.limit),
			Offset:         int(pg.offset),
			IncludeTotal:   includeTotal,
			ForUpdate:      forUpdate,
			KeepsKeys:      lockedBesideReferences[normalizeEntityKey(entity)],
			InitialCapHint: initialResultCapacity(pg.limit),
		},
	}, nil
}

// listInternalWithTotal is the shared implementation for List, ListForUpdate, and ListData.
func (r *PostgresEntityRepository) listInternalWithTotal(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
	forUpdate bool,
	includeTotal bool,
) ([]map[string]any, int64, error) {
	if !forUpdate {
		ctx = r.readCtx(ctx)
	}
	entityKey := normalizeEntityKey(entity)
	eventPrefix := "db.entity.list"
	failureLocation := "repository.PostgresEntityRepository.listInternalWithTotal"
	if forUpdate {
		eventPrefix = "db.entity.list_for_update"
		failureLocation = "repository.PostgresEntityRepository.ListForUpdate"
	}
	list, err := r.prepareList(ctx, entity, filters, limit, offset, forUpdate, includeTotal)
	if err != nil {
		return nil, 0, err
	}
	if forUpdate {
		if err := applyForUpdateLockTimeout(ctx, r.querier(ctx), defaultForUpdateLockTimeout); err != nil {
			return nil, 0, err
		}
	}
	rawRows, total, err := list.store.ListJSON(ctx, list.opts)
	if err != nil {
		logEntityAttrFailure(ctx, eventPrefix+".query_failed", failureLocation, "query", "entity", entityKey, err)
		return nil, 0, err
	}
	out := make([]map[string]any, 0, len(rawRows))
	for _, raw := range rawRows {
		var item map[string]any
		if err := json.Unmarshal(raw, &item); err != nil {
			logEntityAttrFailure(ctx, eventPrefix+".unmarshal_failed", failureLocation, "unmarshal", "entity", entityKey, err)
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, nil
}

// ListWithCursor returns results after the given cursor ID, using keyset
// pagination (WHERE id > cursor). total is 0 unless the caller runs a separate
// Count; remaining is 1 when more rows exist after this page, else 0.
func (r *PostgresEntityRepository) ListWithCursor(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit int32,
	cursor string,
) ([]map[string]any, int64, int64, error) {
	defer TrackQuery(ctx, "ListWithCursor", entity, time.Now(), "postgres_entity_list.ListWithCursor")()
	ctx = r.readCtx(ctx)

	if err := validateKeysetCursor(cursor); err != nil {
		return nil, 0, 0, formatCursorValidationError(err)
	}

	// Bug fix (bug 35): cursor-based list is a read operation; it should enforce
	// the same read-scope rules as List(), not write-scope. Using validateWriteScope
	// here incorrectly blocked read-only callers (super-admins, read-only roles)
	// from paginating through entity lists via cursor.
	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return nil, 0, 0, err
	}
	filters = maps.CloneAnyOrNil(filters)
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return nil, 0, 0, err
	}
	r.dropUnknownFilterColumns(ctx, table, filters)
	columnProjection := extractColumnProjection(filters)
	if limit <= 0 {
		limit = 50
	}

	q := r.querier(ctx)

	whereSQL, args, err := r.compileEntityFilterQuery(ctx, entity, filters, 1)
	if err != nil {
		return nil, 0, 0, err
	}

	whereData := whereSQL
	scopeArgs := append([]any(nil), args...)
	if cursor != "" {
		scopeArgs = append(scopeArgs, cursor)
		whereData += fmt.Sprintf(" AND id > $%d", len(scopeArgs))
	}

	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return nil, 0, 0, err
	}
	entityKey := normalizeEntityKey(entity)
	cols = resolveListColumns(entityKey, cols, columnProjection)
	colList := strings.Join(cols, ", ")
	failureLocation := "repository.PostgresEntityRepository.ListWithCursor"
	eventPrefix := "db.entity.list_cursor"

	fetchLimit := limit + 1
	dataArgs := append(append([]any(nil), scopeArgs...), fetchLimit)
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, 0, 0, err
	}
	dataSQL := pgkit.FormatSQL(
		`SELECT row_to_json(t) FROM (SELECT %s FROM %s %s ORDER BY id ASC LIMIT $%s) t`,
		pgkit.LiteralSQL(colList), tbl, pgkit.LiteralSQL(whereData), pgkit.LiteralSQL(strconv.Itoa(len(dataArgs))),
	).SQL()
	rows, err := q.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		logEntityAttrFailure(ctx, eventPrefix+".query_failed", failureLocation, "query", "entity", entityKey, err)
		return nil, 0, 0, err
	}
	defer rows.Close()

	out, err := scanJSONRows(ctx, rows, initialResultCapacity(fetchLimit), entityKey, failureLocation, eventPrefix, func(raw *[]byte) error {
		return rows.Scan(raw)
	})
	if err != nil {
		return nil, 0, 0, err
	}
	page, remaining := cursorHasMore(out, limit)
	return page, 0, remaining, nil
}

func projectListColumns(all []string, requested []string) []string {
	if len(requested) == 0 {
		return all
	}
	allowed := make(map[string]string, len(all))
	for _, c := range all {
		allowed[strings.ToLower(strings.Trim(c, `"`))] = c
	}
	out := make([]string, 0, len(requested)+2)
	seen := make(map[string]struct{})
	add := func(name string) {
		key := strings.ToLower(strings.Trim(strings.TrimSpace(name), `"`))
		if key == "" {
			return
		}
		column, ok := allowed[key]
		if !ok {
			return
		}
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		out = append(out, column)
	}
	for _, req := range requested {
		add(req)
	}
	add("id")
	add("tenant_id")
	add("company_id")
	if len(out) == 0 {
		return all
	}
	return out
}

func stringifyFieldList(values []any) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
