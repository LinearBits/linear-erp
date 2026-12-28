package refguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"
)

// Use is a column whose rows point at a record of some table and say when they
// were made.
type Use struct {
	Table  string
	Column string
	// typed is the column's type: a parameter of another type would keep the
	// database from using the index.
	typed string
	// field is where the lines in a jsonb column name the record.
	field string
	// except is a condition on rows that are no use, or "".
	except string
}

// loose are the columns that point at a record without a foreign key. One of
// type jsonb holds document lines that name the record in the field named.
var loose = map[string][]struct{ table, column, field string }{
	"customers": {{"sales_deliveries", "customer_id", ""}},
	"products": {
		{"booking_services", "product_id", ""}, {"ticket_types", "product_id", ""}, {"membership_tiers", "product_id", ""},
		{"purchase_requests", "items", "product_id"}, {"recurring_invoices", "items", "product_id"},
	},
	"vendors":    {{"expenses", "supplier_id", ""}},
	"warehouses": {{"purchase_requests", "warehouse_id", ""}, {"recurring_invoices", "warehouse_id", ""}},
}

// LeaveOut makes the rows of table that meet the SQL condition where no use of
// a record.
func LeaveOut(uses []Use, table, where string) {
	for i := range uses {
		if uses[i].Table == table {
			uses[i].except = where
		}
	}
}

// Uses lists the columns that reference the id of table, by the database's own
// foreign keys and by the decoupled ones. A table without created_at is left
// out: its rows are parts of the record, such as a product's barcodes.
func (g *Guard) Uses(ctx context.Context, q Querier, table string) ([]Use, error) {
	ix, err := g.current(ctx)
	if err != nil {
		return nil, err
	}
	var tables, columns []string
	if ix != nil {
		for _, ref := range ix.byRefTable[bare(table)] {
			for i, column := range ref.RefColumns {
				if column == "id" {
					tables, columns = append(tables, ref.Table), append(columns, ref.Columns[i])
				}
			}
		}
	}
	fields := make([]string, len(tables))
	for _, use := range loose[bare(table)] {
		tables, columns, fields = append(tables, use.table), append(columns, use.column), append(fields, use.field)
	}
	rows, err := q.Query(ctx, `
		WITH refs AS (
			SELECT k.conrelid AS child, a.attname::text AS col, '' AS field
			  FROM pg_constraint k
			  JOIN LATERAL unnest(k.conkey, k.confkey) AS p(child_col, parent_col) ON true
			  JOIN pg_attribute parent ON parent.attrelid = k.confrelid AND parent.attnum = p.parent_col AND parent.attname = 'id'
			  JOIN pg_attribute a ON a.attrelid = k.conrelid AND a.attnum = p.child_col
			 WHERE k.contype = 'f' AND k.confrelid = to_regclass($1)
			UNION
			SELECT to_regclass(r.tbl), r.col, r.field FROM unnest($2::text[], $3::text[], $4::text[]) AS r(tbl, col, field)
		)
		SELECT c.relname::text, r.col, format_type(a.atttypid, NULL), r.field
		  FROM refs r
		  JOIN pg_class c ON c.oid = r.child
		  JOIN pg_attribute a ON a.attrelid = r.child AND a.attname = r.col AND NOT a.attisdropped
		 WHERE EXISTS (SELECT 1 FROM pg_attribute d WHERE d.attrelid = r.child AND d.attname = 'created_at' AND NOT d.attisdropped)
		 ORDER BY 1, 2`, table, tables, columns, fields)
	if err != nil {
		return nil, fmt.Errorf("refguard: uses of %s: %w", table, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Use, error) {
		var u Use
		err := row.Scan(&u.Table, &u.Column, &u.typed, &u.field)
		return u, err
	})
}

// Used names a table with a row that points at the record id, or "". A row made
// between from and to came with the record and is no use of it; an older one was
// pointed at the record later.
func Used(ctx context.Context, q Querier, uses []Use, id string, from, to time.Time) (string, error) {
	if len(uses) == 0 {
		return "", nil
	}
	parts := make([]string, len(uses))
	for i, u := range uses {
		column := pgx.Identifier{u.Column}.Sanitize()
		points := column + " = $1::text::" + u.typed
		if u.field != "" {
			points = column + " @> jsonb_build_array(jsonb_build_object('" + u.field + "', $1::text))"
		}
		if u.except != "" {
			points += " AND (" + u.except + ") IS NOT TRUE"
		}
		parts[i] = pgkit.FormatSQL("SELECT '%s' WHERE EXISTS (SELECT 1 FROM %s WHERE %s AND (created_at < $2::timestamptz OR created_at > $3::timestamptz))",
			pgkit.LiteralSQL(u.Table), pgkit.LiteralSQL(pgx.Identifier{u.Table}.Sanitize()), pgkit.LiteralSQL(points)).SQL()
	}
	var table string
	err := q.QueryRow(ctx, strings.Join(parts, " UNION ALL ")+" LIMIT 1", id, from, to).Scan(&table)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("refguard: used: %w", err)
	}
	return table, nil
}
