package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// QueryEngine handles complex dynamic SQL generation for grouping and aggregations.
type QueryEngine struct {
	repo *PostgresEntityRepository
}

func logQueryEngineFailure(ctx context.Context, event, location, step, entity string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String("entity", entity),
	)
}

// allowedAggFunctions is a whitelist of SQL aggregation functions to prevent injection.
var allowedAggFunctions = map[string]bool{
	"SUM": true, "COUNT": true, "AVG": true, "MIN": true, "MAX": true,
}

// allowedDateGroupings is a whitelist of DATE_TRUNC intervals.
var allowedDateGroupings = map[string]string{
	"day": "day", "week": "week", "month": "month", "quarter": "quarter", "year": "year",
}

// allowedSortDirections is a whitelist of ORDER BY directions.
var allowedSortDirections = map[string]string{
	"ASC": "ASC", "DESC": "DESC",
}

// analyticalSort represents a single deterministic ORDER BY term for analytical
// queries. Field is validated with safeColumn and Direction against
// allowedSortDirections before being emitted.
type analyticalSort struct {
	Field     string
	Direction string
}

func NewQueryEngine(repo *PostgresEntityRepository) *QueryEngine {
	return &QueryEngine{repo: repo}
}

// BuildQuery constructs a SQL query and arguments based on QueryOptions.
func (e *QueryEngine) BuildQuery(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) (string, []any, error) {
	if len(groupBy) == 0 && len(aggregations) == 0 {
		return "", nil, fmt.Errorf("analytical query requires at least one group_by or aggregation")
	}

	table, err := e.repo.resolveReadTable(entity)
	if err != nil {
		logQueryEngineFailure(ctx, "repository.analytical.build.resolve_table_failed", "repository.QueryEngine.BuildQuery", "resolve_table", entity, err)
		return "", nil, err
	}

	var selects []string
	var groupBys []string

	// Add group by columns
	for _, g := range groupBy {
		field, err := e.requireAnalyticalColumn(ctx, table, g.Field, "group by")
		if err != nil {
			return "", nil, err
		}
		if !safeColumn.MatchString(field) {
			return "", nil, fmt.Errorf("invalid group by column: %s", g.Field)
		}
		col := field
		if g.DateGrouping != "" {
			interval, ok := allowedDateGroupings[strings.ToLower(g.DateGrouping)]
			if !ok {
				return "", nil, fmt.Errorf(
					"unsupported date grouping: %s (allowed: day, week, month, quarter, year)",
					g.DateGrouping,
				)
			}
			col = fmt.Sprintf("DATE_TRUNC('%s', %s)", interval, field)
		}
		selects = append(selects, fmt.Sprintf("%s AS %s", col, field))
		groupBys = append(groupBys, col)
	}

	// Add aggregations
	for _, a := range aggregations {
		aggFunc := strings.ToUpper(strings.TrimSpace(a.Type))
		if !allowedAggFunctions[aggFunc] {
			return "", nil, fmt.Errorf(
				"unsupported aggregation function: %s (allowed: SUM, COUNT, AVG, MIN, MAX)",
				a.Type,
			)
		}

		// COUNT(*) special case: when no column (or "*") is supplied, emit a total
		// row/group count instead of COUNT(<column>), which counts only non-NULL
		// values. The other aggregations always require a real column.
		if aggFunc == "COUNT" && (a.Field == "" || a.Field == "*") {
			alias := a.Alias
			if alias == "" {
				alias = "count_all"
			}
			if !safeColumn.MatchString(alias) {
				return "", nil, fmt.Errorf("invalid aggregation alias: %s", alias)
			}
			selects = append(selects, fmt.Sprintf("COUNT(*) AS %s", alias))
			continue
		}

		field, err := e.requireAnalyticalColumn(ctx, table, a.Field, "aggregation")
		if err != nil {
			return "", nil, err
		}
		alias := a.Alias
		if alias == "" {
			alias = fmt.Sprintf("%s_%s", strings.ToLower(aggFunc), field)
		}
		if !safeColumn.MatchString(alias) {
			return "", nil, fmt.Errorf("invalid aggregation alias: %s", alias)
		}
		// NOTE: COUNT(<column>) counts only rows where <column> IS NOT NULL.
		// Callers wanting a total row/group count should omit Field (or pass "*").
		selects = append(selects, fmt.Sprintf("%s(%s) AS %s", aggFunc, field, alias))
	}

	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return "", nil, err
	}
	query := pgkit.FormatSQL("SELECT %s FROM %s", pgkit.LiteralSQL(strings.Join(selects, ", ")), tbl).SQL()

	// Build WHERE clause
	where, args, err := e.repo.compileEntityFilterQuery(ctx, entity, filters, 1)
	if err != nil {
		logQueryEngineFailure(ctx, "repository.analytical.build.filter_failed", "repository.QueryEngine.BuildQuery", "compile_filter", entity, err)
		return "", nil, err
	}
	if where != "" {
		query += " " + where
	}

	// Build GROUP BY clause
	if len(groupBys) > 0 {
		query += " GROUP BY " + strings.Join(groupBys, ", ")
	}

	// Build ORDER BY clause. A deterministic ordering is required so that
	// LIMIT/OFFSET pagination yields stable, non-overlapping pages. No explicit
	// sort is supplied today; default to the GROUP BY columns when grouping is
	// present so paginated analytical results are reproducible.
	orderBy, err := buildAnalyticalOrderBy(nil, groupBys)
	if err != nil {
		logQueryEngineFailure(ctx, "repository.analytical.build.order_by_failed", "repository.QueryEngine.BuildQuery", "order_by", entity, err)
		return "", nil, err
	}
	if orderBy != "" {
		query += " " + orderBy
	}

	// Build LIMIT/OFFSET with the list contract: default limit<=0 to 50, cap
	// limits at 1000, clamp negative offsets, and reject deep offsets.
	pg, err := normalizeOffsetPagination(opts.Limit, opts.Offset)
	if err != nil {
		return "", nil, err
	}
	query += fmt.Sprintf(" LIMIT %d OFFSET %d", pg.limit, pg.offset)

	return query, args, nil
}

func (e *QueryEngine) requireAnalyticalColumn(ctx context.Context, table, rawField, purpose string) (string, error) {
	field := strings.TrimSpace(rawField)
	if !safeColumn.MatchString(field) {
		return "", fmt.Errorf("invalid %s column: %s", purpose, rawField)
	}
	if e.repo != nil && e.repo.db != nil && !e.repo.tableHasColumn(ctx, table, field) {
		return "", fmt.Errorf("unknown %s column: %s", purpose, rawField)
	}
	return field, nil
}

// buildAnalyticalOrderBy renders a validated ORDER BY clause. Explicit sort
// terms (validated against safeColumn and allowedSortDirections) take
// precedence; when none are given but grouping is present, the GROUP BY columns
// provide a deterministic default ordering. Returns "" when there is nothing to
// order by.
func buildAnalyticalOrderBy(sorts []analyticalSort, groupBys []string) (string, error) {
	if len(sorts) > 0 {
		terms := make([]string, 0, len(sorts))
		for _, s := range sorts {
			if !safeColumn.MatchString(s.Field) {
				return "", fmt.Errorf("invalid sort column: %s", s.Field)
			}
			dir := strings.ToUpper(strings.TrimSpace(s.Direction))
			if dir == "" {
				dir = "ASC"
			}
			validDir, ok := allowedSortDirections[dir]
			if !ok {
				return "", fmt.Errorf("invalid sort direction: %s (allowed: ASC, DESC)", s.Direction)
			}
			terms = append(terms, fmt.Sprintf("%s %s", s.Field, validDir))
		}
		return "ORDER BY " + strings.Join(terms, ", "), nil
	}

	if len(groupBys) > 0 {
		// groupBys are already validated expressions (safeColumn columns or
		// whitelisted DATE_TRUNC expressions) emitted earlier in BuildQuery.
		return "ORDER BY " + strings.Join(groupBys, ", "), nil
	}

	return "", nil
}

// Query executes a complex analytical query and returns normalized results.
func (e *QueryEngine) Query(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	sql, args, err := e.BuildQuery(ctx, entity, opts, filters, groupBy, aggregations)
	if err != nil {
		return nil, err
	}

	// Use row_to_json to simplify decoding of dynamic columns
	sql = pgkit.FormatSQL("SELECT row_to_json(t) FROM (%s) t", pgkit.LiteralSQL(sql)).SQL()

	start := time.Now()
	rows, err := e.repo.querier(ctx).Query(ctx, sql, args...)
	if err != nil {
		logQueryEngineFailure(ctx, "repository.analytical.query.failed", "repository.QueryEngine.Query", "query", entity, err)
		return nil, fmt.Errorf("analytical query for %q: %w", entity, err)
	}
	defer rows.Close()

	var results []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logQueryEngineFailure(ctx, "repository.analytical.query.scan_failed", "repository.QueryEngine.Query", "scan", entity, err)
			return nil, fmt.Errorf("analytical query for %q: %w", entity, err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			logQueryEngineFailure(ctx, "repository.analytical.query.unmarshal_failed", "repository.QueryEngine.Query", "unmarshal", entity, err)
			return nil, fmt.Errorf("analytical query for %q: %w", entity, err)
		}
		results = append(results, m)
	}
	if err := rows.Err(); err != nil {
		logQueryEngineFailure(ctx, "repository.analytical.query.rows_err", "repository.QueryEngine.Query", "rows_err", entity, err)
		return nil, fmt.Errorf("analytical query for %q: %w", entity, err)
	}

	// Avoid logging raw SQL/args at info level (args may contain filter values);
	// keep attributable metadata only.
	logging.InfraEvent(
		ctx,
		slog.LevelDebug,
		"repository.query.executed",
		slog.String(logging.FieldModule, "repository"),
		slog.String(logging.FieldOperation, "analytical_query"),
		slog.String("entity", entity),
		slog.Int("group_by_count", len(groupBy)),
		slog.Int("aggregation_count", len(aggregations)),
		slog.Int("rows", len(results)),
		slog.Duration("elapsed", time.Since(start)),
	)

	return results, nil
}
