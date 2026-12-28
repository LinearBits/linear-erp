package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// ListJSONOpts configures a row_to_json + count(*) list query.
// WhereSQL must be a parameterised fragment without the WHERE keyword
// (e.g. "tenant_id=$1 AND company_id=$2 AND deleted_at IS NULL").
type ListJSONOpts struct {
	Table    string
	WhereSQL string
	Args     []any
	// OrderBy is a safe ORDER BY clause without the ORDER BY keyword.
	// Empty defaults to "created_at DESC NULLS LAST, id".
	OrderBy string
	Limit   int
	Offset  int
}

// ListJSON runs:
//
//	SELECT row_to_json(t), (SELECT count(*) FROM table WHERE …)
//	FROM table t WHERE … ORDER BY … LIMIT/OFFSET
func ListJSON(ctx context.Context, q db.DBTX, opts ListJSONOpts) ([]json.RawMessage, int64, error) {
	table := sanitizeColumnName(opts.Table)
	if table == "" {
		return nil, 0, fmt.Errorf("invalid table name")
	}
	where := strings.TrimSpace(opts.WhereSQL)
	if where == "" {
		return nil, 0, fmt.Errorf("where clause is required")
	}
	orderBy := strings.TrimSpace(opts.OrderBy)
	if orderBy == "" {
		orderBy = "created_at DESC NULLS LAST, id"
	} else if err := validateOrderBy(orderBy); err != nil {
		return nil, 0, err
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, 0, err
	}
	whereFrag := pgkit.LiteralSQL(where)
	orderFrag := pgkit.LiteralSQL(orderBy)
	limitPos := pgkit.LiteralSQL(fmt.Sprintf("%d", len(opts.Args)+1))
	offsetPos := pgkit.LiteralSQL(fmt.Sprintf("%d", len(opts.Args)+2))
	sql := pgkit.FormatSQL(
		`SELECT row_to_json(t), (SELECT count(*) FROM %s WHERE %s) FROM %s t WHERE %s ORDER BY %s LIMIT $%s OFFSET $%s`,
		tbl, whereFrag, tbl, whereFrag, orderFrag, limitPos, offsetPos,
	).SQL()
	args := append(append([]any{}, opts.Args...), limit, offset)

	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	raw, total, err := scanJSONRowsWithTotal(rows)
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	// The total rides on the rows: a page past the last row has none, so it
	// is counted on its own (as EntityStore.ListJSON does).
	if len(raw) == 0 && offset > 0 {
		countSQL := pgkit.FormatSQL("SELECT count(*) FROM %s WHERE %s", tbl, whereFrag).SQL()
		if err := q.QueryRow(ctx, countSQL, opts.Args...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return raw, total, nil
}

// ScanListJSON is ListJSON plus typed JSON unmarshal into []T.
func ScanListJSON[T any](ctx context.Context, q db.DBTX, opts ListJSONOpts) ([]T, int64, error) {
	raw, total, err := ListJSON(ctx, q, opts)
	if err != nil {
		return nil, 0, err
	}
	items := make([]T, 0, len(raw))
	for _, row := range raw {
		var item T
		if err := json.Unmarshal(row, &item); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, nil
}

// ScanJSONRowsWithTotal drains rows shaped as (json, total) into typed items.
// Use when the SQL cannot be expressed via ListJSON (joins / subqueries).
func ScanJSONRowsWithTotal[T any](rows pgx.Rows) ([]T, int64, error) {
	raw, total, err := scanJSONRowsWithTotal(rows)
	if err != nil {
		return nil, 0, err
	}
	items := make([]T, 0, len(raw))
	for _, row := range raw {
		var item T
		if err := json.Unmarshal(row, &item); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, nil
}

func scanJSONRowsWithTotal(rows pgx.Rows) ([]json.RawMessage, int64, error) {
	out := make([]json.RawMessage, 0)
	var total int64
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, json.RawMessage(append([]byte(nil), raw...)))
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func validateOrderBy(orderBy string) error {
	// Allow "col ASC/DESC NULLS LAST/FIRST" lists separated by commas.
	parts := strings.Split(orderBy, ",")
	for _, part := range parts {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			return fmt.Errorf("invalid order by clause")
		}
		if sanitizeColumnName(fields[0]) == "" {
			return fmt.Errorf("invalid order by column %q", fields[0])
		}
		for i := 1; i < len(fields); i++ {
			tok := strings.ToUpper(fields[i])
			switch tok {
			case "ASC", "DESC", "NULLS", "FIRST", "LAST":
				continue
			default:
				return fmt.Errorf("invalid order by token %q", fields[i])
			}
		}
	}
	return nil
}
