package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	reportDefaultRows = 100
	reportMaxRows     = 1000
	reportMaxOutputs  = 16
	reportMaxDays     = 8
)

// reportTable is what the report SQL needs to know about the entity's table.
type reportTable interface {
	hasColumn(column string) bool
	// columnType is the column's SQL type as Postgres names it ("date",
	// "timestamp with time zone").
	columnType(column string) (string, error)
}

// reportSQL is the parts of a report's SQL beyond the entity filters: the
// SELECT list, GROUP BY and ORDER BY, the day predicates to add to the WHERE,
// and the parameters those parts use, numbered after the filters'.
type reportSQL struct {
	selectList string
	groupBy    string
	orderBy    string
	where      []string
	args       []any
}

func quoteIdent(name string) string { return `"` + name + `"` }

// reportSQLBuilder writes a report's SQL. Every identifier is checked against
// the table before it is written; values never are (they are parameters).
type reportSQLBuilder struct {
	table      reportTable
	zone       string
	firstParam int
	args       []any
	zoneParam  string
}

func (b *reportSQLBuilder) param(value any) string {
	b.args = append(b.args, value)
	return fmt.Sprintf("$%d", b.firstParam+len(b.args)-1)
}

func (b *reportSQLBuilder) column(field, purpose string) (string, error) {
	field = strings.TrimSpace(field)
	if !safeColumn.MatchString(field) || entitypolicy.IsSecretField(field) || !b.table.hasColumn(field) {
		return "", apperr.BadRequest(fmt.Sprintf("unknown report %s: %q", purpose, field))
	}
	return field, nil
}

// dayOf is the SQL of the calendar day (as a timestamp or date) a date column
// stands for. A moment kept as midnight UTC is a calendar date written by a
// date picker and is that date wherever the company is; any other moment is
// the day it falls on in the report's time zone. The second result reports a
// moment column, as opposed to a date.
func (b *reportSQLBuilder) dayOf(field string) (string, bool, error) {
	kind, err := b.table.columnType(field)
	if err != nil {
		return "", false, err
	}
	ident := quoteIdent(field)
	switch kind {
	case "timestamp with time zone":
		if b.zoneParam == "" {
			b.zoneParam = b.param(b.zone)
		}
		return fmt.Sprintf("(CASE WHEN (%s AT TIME ZONE 'UTC')::time = TIME '00:00' THEN %s AT TIME ZONE 'UTC' ELSE %s AT TIME ZONE %s::text END)",
			ident, ident, ident, b.zoneParam), true, nil
	case "timestamp without time zone", "date":
		return ident, false, nil
	default:
		return "", false, apperr.BadRequest(fmt.Sprintf("report column %q is not a date", field))
	}
}

func reportDay(value, what string) (string, error) {
	value = strings.TrimSpace(value)
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return "", apperr.BadRequest(fmt.Sprintf("%s must be a day written YYYY-MM-DD", what))
	}
	return value, nil
}

// buildReportSQL writes the parts of a report's SQL. zone is the IANA time
// zone days are cut in, and firstParam the number of its first parameter.
func buildReportSQL(query plugincaps.ReportQuery, table reportTable, zone string, firstParam int) (reportSQL, error) {
	outputs := len(query.Columns) + len(query.Aggregations)
	switch {
	case outputs == 0:
		return reportSQL{}, apperr.BadRequest("a report needs at least one column or measure")
	case outputs > reportMaxOutputs:
		return reportSQL{}, apperr.BadRequest(fmt.Sprintf("a report has at most %d columns and measures", reportMaxOutputs))
	case len(query.Days) > reportMaxDays:
		return reportSQL{}, apperr.BadRequest(fmt.Sprintf("a report has at most %d day filters", reportMaxDays))
	}
	b := &reportSQLBuilder{table: table, zone: zone, firstParam: firstParam}

	var out reportSQL
	selects := make([]string, 0, outputs)
	position := make(map[string]int, outputs)
	name := func(output string) error {
		if _, taken := position[output]; taken {
			return apperr.BadRequest(fmt.Sprintf("report output %q is named twice", output))
		}
		position[output] = len(selects) + 1
		return nil
	}

	for _, col := range query.Columns {
		field, err := b.column(col.Field, "column")
		if err != nil {
			return reportSQL{}, err
		}
		if err := name(field); err != nil {
			return reportSQL{}, err
		}
		expr := quoteIdent(field)
		if bucket := strings.ToLower(strings.TrimSpace(col.DateBucket)); bucket != "" {
			interval, ok := allowedDateGroupings[bucket]
			if !ok {
				return reportSQL{}, apperr.BadRequest(fmt.Sprintf("unknown date bucket %q (day, week, month, quarter or year)", col.DateBucket))
			}
			day, _, err := b.dayOf(field)
			if err != nil {
				return reportSQL{}, err
			}
			expr = fmt.Sprintf("to_char(date_trunc('%s', %s), 'YYYY-MM-DD')", interval, day)
		}
		selects = append(selects, expr+" AS "+quoteIdent(field))
	}

	for _, agg := range query.Aggregations {
		fn := strings.ToUpper(strings.TrimSpace(agg.Type))
		if !allowedAggFunctions[fn] {
			return reportSQL{}, apperr.BadRequest(fmt.Sprintf("unknown report aggregation %q (sum, avg, min, max or count)", agg.Type))
		}
		alias := strings.TrimSpace(agg.Alias)
		if !safeColumn.MatchString(alias) {
			return reportSQL{}, apperr.BadRequest(fmt.Sprintf("invalid report measure name %q", agg.Alias))
		}
		if err := name(alias); err != nil {
			return reportSQL{}, err
		}
		var expr string
		switch field := strings.TrimSpace(agg.Field); {
		case fn == "COUNT" && (field == "" || field == "*"):
			expr = "COUNT(*)"
		default:
			checked, err := b.column(field, "measure")
			if err != nil {
				return reportSQL{}, err
			}
			expr = fmt.Sprintf("%s(%s)", fn, quoteIdent(checked))
			if fn == "SUM" {
				expr = "COALESCE(" + expr + ", 0)"
			}
		}
		selects = append(selects, expr+" AS "+quoteIdent(alias))
	}
	out.selectList = strings.Join(selects, ", ")

	for _, days := range query.Days {
		field, err := b.column(days.Field, "day filter")
		if err != nil {
			return reportSQL{}, err
		}
		day, moment, err := b.dayOf(field)
		if err != nil {
			return reportSQL{}, err
		}
		ident := quoteIdent(field)
		if strings.TrimSpace(days.From) != "" {
			from, err := reportDay(days.From, "the first day")
			if err != nil {
				return reportSQL{}, err
			}
			ref := b.param(from)
			out.where = append(out.where, fmt.Sprintf("(%s)::date >= %s::date", day, ref))
			if moment {
				// A bound the column's index can use; the day test above is exact.
				out.where = append(out.where, fmt.Sprintf("%s >= (%s::date - 2)", ident, ref))
			}
		}
		if strings.TrimSpace(days.To) != "" {
			to, err := reportDay(days.To, "the last day")
			if err != nil {
				return reportSQL{}, err
			}
			ref := b.param(to)
			out.where = append(out.where, fmt.Sprintf("(%s)::date <= %s::date", day, ref))
			if moment {
				out.where = append(out.where, fmt.Sprintf("%s < (%s::date + 3)", ident, ref))
			}
		}
	}

	grouped := len(query.Aggregations) > 0
	if grouped && len(query.Columns) > 0 {
		ordinals := make([]string, len(query.Columns))
		for i := range query.Columns {
			ordinals[i] = fmt.Sprint(i + 1)
		}
		out.groupBy = " GROUP BY " + strings.Join(ordinals, ", ")
	}

	// The order is always total, so a cut list is the same list every time:
	// the asked-for sort, then the columns, then (for plain rows) the id.
	var order []string
	ordered := make(map[int]bool, outputs)
	for _, sort := range query.Sort {
		at, ok := position[strings.TrimSpace(sort.Key)]
		if !ok {
			return reportSQL{}, apperr.BadRequest(fmt.Sprintf("a report is sorted by one of its own columns or measures, not %q", sort.Key))
		}
		if ordered[at] {
			continue
		}
		ordered[at] = true
		direction := "ASC"
		if sort.Desc {
			direction = "DESC"
		}
		order = append(order, fmt.Sprintf("%d %s NULLS LAST", at, direction))
	}
	for i := range query.Columns {
		if !ordered[i+1] {
			order = append(order, fmt.Sprintf("%d ASC NULLS LAST", i+1))
		}
	}
	if !grouped && table.hasColumn("id") {
		order = append(order, quoteIdent("id")+" ASC")
	}
	if len(order) > 0 {
		out.orderBy = " ORDER BY " + strings.Join(order, ", ")
	}
	out.args = b.args
	return out, nil
}

// reportFilterKeys are the filter keys that are instructions to the query
// builder, not columns.
var reportFilterKeys = map[string]bool{
	includeDeletedFilterKey:          true,
	onlyDeletedFilterKey:             true,
	includeArchivedFilterKey:         true,
	includeArchivedProductsFilterKey: true,
}

type postgresReportTable struct {
	ctx   context.Context
	repo  *PostgresEntityRepository
	table string
}

func (t postgresReportTable) hasColumn(column string) bool {
	return t.repo.tableHasColumn(t.ctx, t.table, column)
}

func (t postgresReportTable) columnType(column string) (string, error) {
	var kind string
	err := t.repo.querier(t.ctx).QueryRow(t.ctx,
		`SELECT format_type(a.atttypid, NULL) FROM pg_attribute a
WHERE a.attrelid = to_regclass($1) AND a.attname = $2 AND a.attnum > 0 AND NOT a.attisdropped`,
		t.table, column).Scan(&kind)
	if err != nil {
		return "", fmt.Errorf("type of column %s.%s: %w", t.table, column, err)
	}
	return kind, nil
}

// QueryReport runs a report over one entity (plugincaps.ReportReader).
func (r *PostgresEntityRepository) QueryReport(ctx context.Context, entity string, query plugincaps.ReportQuery) ([]map[string]any, error) {
	defer TrackQuery(ctx, "QueryReport", entity, time.Now(), "postgres_report_query.QueryReport")()
	ctx = r.readCtx(ctx)
	entityKey := normalizeEntityKey(entity)
	if err := validateReadScope(entityKey, tenant.FromContext(ctx)); err != nil {
		return nil, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return nil, err
	}
	columns := postgresReportTable{ctx: ctx, repo: r, table: table}

	// The "own records" scope names created_by; a table that keeps its owner
	// in another column is filtered on that one, as a list is.
	filters := maps.Clone(query.Filters)
	if filters == nil {
		filters = map[string]any{}
	}
	r.resolveOwnerFilterColumn(ctx, table, filters)
	// A list drops a filter on a column the table lacks. A report that did
	// would count rows it was told to leave out.
	for key := range filters {
		if reportFilterKeys[key] {
			continue
		}
		if !safeColumn.MatchString(key) || !columns.hasColumn(key) {
			return nil, apperr.BadRequest(fmt.Sprintf("unknown report filter: %q", key))
		}
	}
	zone := strings.TrimSpace(query.TimeZone)
	if zone == "" {
		zone = "UTC"
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return nil, apperr.BadRequest(fmt.Sprintf("unknown time zone %q", query.TimeZone))
	}

	whereSQL, args, err := r.compileEntityFilterQuery(ctx, entity, filters, 1)
	if err != nil {
		return nil, err
	}
	parts, err := buildReportSQL(query, columns, zone, len(args)+1)
	if err != nil {
		return nil, err
	}
	args = append(args, parts.args...)
	if len(parts.where) > 0 {
		days := strings.Join(parts.where, " AND ")
		if strings.TrimSpace(whereSQL) == "" {
			whereSQL = "WHERE " + days
		} else {
			whereSQL += " AND " + days
		}
	}
	limit := query.Limit
	if limit <= 0 {
		limit = reportDefaultRows
	}
	limit = min(limit, reportMaxRows)

	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL("SELECT row_to_json(t) FROM (SELECT %s FROM %s %s%s%s LIMIT %s) t",
		pgkit.LiteralSQL(parts.selectList), tbl, pgkit.LiteralSQL(whereSQL), pgkit.LiteralSQL(parts.groupBy), pgkit.LiteralSQL(parts.orderBy), pgkit.LiteralSQL(strconv.Itoa(int(limit)))).SQL()

	ctx, cancel := withListQueryTimeout(ctx)
	defer cancel()
	rows, err := r.querier(ctx).Query(ctx, sql, args...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.report.query_failed", "repository.PostgresEntityRepository.QueryReport", "query", "entity", entityKey, err)
		return nil, fmt.Errorf("report over %q: %w", entity, err)
	}
	defer rows.Close()

	results := make([]map[string]any, 0, initialResultCapacity(limit))
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logEntityAttrFailure(ctx, "db.entity.report.scan_failed", "repository.PostgresEntityRepository.QueryReport", "scan", "entity", entityKey, err)
			return nil, fmt.Errorf("report over %q: %w", entity, err)
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return nil, fmt.Errorf("report over %q: %w", entity, err)
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, "db.entity.report.rows_err", "repository.PostgresEntityRepository.QueryReport", "rows_err", "entity", entityKey, err)
		return nil, fmt.Errorf("report over %q: %w", entity, err)
	}
	return results, nil
}
