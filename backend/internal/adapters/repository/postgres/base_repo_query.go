package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

var safeColumnRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (r *BaseRepository[T]) logQueryFailure(ctx context.Context, event, location, step string, err error) {
	logging.InfraEvent(
		ctx,
		logging.InfraLevel(err),
		event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String("table", r.table),
	)
}

func (r *BaseRepository[T]) readQueryCtx(ctx context.Context) context.Context {
	return r.entityStore().ReadQueryCtx(ctx)
}

func (r *BaseRepository[T]) List(
	ctx context.Context,
	tenantID, companyID string,
	options store.QueryOptions,
) (store.ListResult[T], error) {
	ctx = r.readQueryCtx(ctx)
	out, err := ListTyped[T](r.entityStore(), ctx, tenantID, companyID, options)
	if err != nil {
		r.logQueryFailure(ctx, "db.base.list.query_failed", "postgres.BaseRepository.List", "query", err)
		return store.ListResult[T]{}, err
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "db.query.list.meta",
		slog.String("table", r.table),
		slog.String("query_fingerprint", "List:"+r.table),
		slog.Int("limit", int(options.Pagination.Limit)),
		slog.Int("offset", int(options.Pagination.Offset)),
		slog.Int("returned_rows", len(out.Items)),
		slog.Int64("total_rows", out.Total),
		slog.String("count_strategy", "scalar_subquery"),
	)
	return out, nil
}

func (r *BaseRepository[T]) ListData(
	ctx context.Context,
	tenantID, companyID string,
	options store.QueryOptions,
) ([]T, error) {
	ctx = r.readQueryCtx(ctx)
	out, err := ListDataTyped[T](r.entityStore(), ctx, tenantID, companyID, options)
	if err != nil {
		r.logQueryFailure(ctx, "db.base.list_data.query_failed", "postgres.BaseRepository.ListData", "query", err)
		return nil, err
	}
	return out, nil
}

func (r *BaseRepository[T]) Count(
	ctx context.Context,
	tenantID, companyID string,
	filters []store.FilterOption,
) (int64, error) {
	ctx = r.readQueryCtx(ctx)
	total, err := r.entityStore().Count(ctx, tenantID, companyID, filters)
	if err != nil {
		r.logQueryFailure(ctx, "db.base.aggregate.count_failed", "postgres.BaseRepository.Count", "scan", err)
	}
	return total, err
}

func (r *BaseRepository[T]) CountByScope(ctx context.Context, tenantID, companyID string) (int64, error) {
	return r.Count(ctx, tenantID, companyID, nil)
}

func (r *BaseRepository[T]) Sum(
	ctx context.Context,
	tenantID, companyID, field string,
	filters []store.FilterOption,
) (float64, error) {
	ctx = r.readQueryCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	col := sanitizeColumnName(field)
	if col == "" {
		return 0, fmt.Errorf("invalid field for sum: %s", field)
	}

	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if tenantID != "" {
		args = append(args, tenantID)
		where = append(where, fmt.Sprintf("tenant_id = $%d", len(args)))
	}
	if companyID != "" && r.requiresCompanyScope() {
		args = append(args, companyID)
		where = append(where, fmt.Sprintf("company_id = $%d", len(args)))
	}
	where, args = appendSafeFilterClauses(where, args, filters)
	colIdent, err := pgkit.Ident(col)
	if err != nil {
		return 0, err
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return 0, err
	}
	q := pgkit.FormatSQL("SELECT COALESCE(SUM(%s), 0) FROM %s WHERE %s", colIdent, tbl, pgkit.LiteralSQL(strings.Join(where, " AND "))).SQL()
	var sum float64
	err = Querier(ctx, r.db).QueryRow(ctx, q, args...).Scan(&sum)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.aggregate.sum_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "postgres.BaseRepository.Sum"),
			slog.String(logging.FieldFailureStep, "scan"),
			slog.String("table", r.table),
			slog.String("field", col),
		)
	}
	return sum, err
}

func (r *BaseRepository[T]) Exists(ctx context.Context, tenantID, companyID, id string) (bool, error) {
	ctx = r.readQueryCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return false, err
	}
	where := "id = $1 AND deleted_at IS NULL"
	args := []any{id}
	if r.pinsTenant(tenantID) {
		args = append(args, tenantID)
		where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
	}
	if r.requiresCompanyScope() {
		args = append(args, companyID)
		where += fmt.Sprintf(" AND company_id = $%d", len(args))
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return false, err
	}
	q := pgkit.FormatSQL("SELECT EXISTS(SELECT 1 FROM %s WHERE %s)", tbl, pgkit.LiteralSQL(where)).SQL()
	var ok bool
	err = Querier(ctx, r.db).QueryRow(ctx, q, args...).Scan(&ok)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.exists.failed",
			logging.ErrorAttr(err),
			slog.String("table", r.table),
			slog.String("id", id),
		)
	}
	return ok, err
}

func appendSafeFilterClauses(where []string, args []any, filters []store.FilterOption) ([]string, []any) {
	for _, f := range filters {
		if f.Field == "" {
			continue
		}
		col := sanitizeColumnName(f.Field)
		if col == "" {
			continue
		}
		var op string
		switch strings.ToLower(f.Op) {
		case "eq", "=", "":
			op = "="
		case "neq", "!=", "<>":
			op = "!="
		case "gt", ">":
			op = ">"
		case "gte", ">=":
			op = ">="
		case "lt", "<":
			op = "<"
		case "lte", "<=":
			op = "<="
		case "like":
			// B-P3: use full-text search (tsvector) as the primary strategy for
			// the "like" operator. Falls back to strpos on the value treated as a
			// literal substring, which avoids ILIKE metacharacter injection and
			// handles Unicode (e.g. Arabic) reliably.
			strVal := fmt.Sprintf("%v", f.Value)
			args = append(args, strVal)
			idx := len(args)
			// Primary: to_tsvector @@ plainto_tsquery for word-level FTS.
			// Fallback: strpos(lower(col::text), lower(term)) > 0 for substring match.
			where = append(where, fmt.Sprintf(
				"(to_tsvector('simple', COALESCE(%s::text, '')) @@ plainto_tsquery('simple', $%d) OR strpos(lower(COALESCE(%s::text, '')), lower($%d::text)) > 0)",
				col, idx, col, idx,
			))
			continue
		case "in":
			vals, ok := normalizeInValues(f.Value)
			if !ok {
				continue
			}
			if len(vals) == 0 {
				where = append(where, "FALSE")
				continue
			}
			if len(vals) > maxInListPlaceholders {
				// A long list goes as one array parameter. It used to be cut
				// to its first 500 values, silently losing rows.
				args = append(args, inListText(vals))
				where = append(where, fmt.Sprintf("%s::text = ANY($%d::text[])", col, len(args)))
				continue
			}
			ph := make([]string, 0, len(vals))
			for _, v := range vals {
				args = append(args, v)
				ph = append(ph, fmt.Sprintf("$%d", len(args)))
			}
			where = append(where, fmt.Sprintf("%s IN (%s)", col, strings.Join(ph, ", ")))
			continue
		case "notin", "not_in", "nin":
			vals, ok := normalizeInValues(f.Value)
			if !ok || len(vals) == 0 {
				continue
			}
			if len(vals) > maxInListPlaceholders {
				// Cut to 500 values, NOT IN returned rows the caller excluded.
				// (Like NOT IN, a NULL column value matches neither form.)
				args = append(args, inListText(vals))
				where = append(where, fmt.Sprintf("%s::text <> ALL($%d::text[])", col, len(args)))
				continue
			}
			ph := make([]string, 0, len(vals))
			for _, v := range vals {
				args = append(args, v)
				ph = append(ph, fmt.Sprintf("$%d", len(args)))
			}
			where = append(where, fmt.Sprintf("%s NOT IN (%s)", col, strings.Join(ph, ", ")))
			continue
		default:
			continue
		}
		args = append(args, f.Value)
		where = append(where, fmt.Sprintf("%s %s $%d", col, op, len(args)))
	}
	return where, args
}

// maxInListPlaceholders is the longest in / not_in list sent as one
// placeholder per value; longer lists are compared as text against one array.
const maxInListPlaceholders = 500

// inListText renders list values as the text Postgres compares col::text with.
func inListText(vals []any) []string {
	out := make([]string, len(vals))
	for i, v := range vals {
		out[i] = fmt.Sprint(v)
	}
	return out
}

func normalizeInValues(v any) ([]any, bool) {
	if v == nil {
		return nil, false
	}
	switch x := v.(type) {
	case []string:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, true
	case []any:
		return x, true
	case []int:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, true
	case []int64:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, true
	case []float64:
		out := make([]any, len(x))
		for i := range x {
			out[i] = x[i]
		}
		return out, true
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() != reflect.Slice {
			return nil, false
		}
		n := rv.Len()
		out := make([]any, n)
		for i := 0; i < n; i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, true
	}
}

func sanitizeColumnName(name string) string {
	name = strings.TrimSpace(name)
	if safeColumnRe.MatchString(name) {
		return name
	}
	return ""
}
