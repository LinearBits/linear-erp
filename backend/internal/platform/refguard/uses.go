package refguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Use is a column whose rows point at a record of some table and say when they
// were made.
type Use struct {
	Table  string
	Column string
	// typed is the column's type: a parameter of another type would keep the
	// database from using the index.
	typed string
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
	rows, err := q.Query(ctx, `
		WITH refs AS (
			SELECT k.conrelid AS child, a.attname::text AS col
			  FROM pg_constraint k
			  JOIN LATERAL unnest(k.conkey, k.confkey) AS p(child_col, parent_col) ON true
			  JOIN pg_attribute parent ON parent.attrelid = k.confrelid AND parent.attnum = p.parent_col AND parent.attname = 'id'
			  JOIN pg_attribute a ON a.attrelid = k.conrelid AND a.attnum = p.child_col
			 WHERE k.contype = 'f' AND k.confrelid = to_regclass($1)
			UNION
			SELECT to_regclass(r.tbl), r.col FROM unnest($2::text[], $3::text[]) AS r(tbl, col)
		)
		SELECT c.relname::text, r.col, format_type(a.atttypid, NULL)
		  FROM refs r
		  JOIN pg_class c ON c.oid = r.child
		  JOIN pg_attribute a ON a.attrelid = r.child AND a.attname = r.col AND NOT a.attisdropped
		 WHERE EXISTS (SELECT 1 FROM pg_attribute d WHERE d.attrelid = r.child AND d.attname = 'created_at' AND NOT d.attisdropped)
		 ORDER BY 1, 2`, table, tables, columns)
	if err != nil {
		return nil, fmt.Errorf("refguard: uses of %s: %w", table, err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Use, error) {
		var u Use
		err := row.Scan(&u.Table, &u.Column, &u.typed)
		return u, err
	})
}

// UsedSince names a table with a row that points at the record id and was made
// after since, or "".
func UsedSince(ctx context.Context, q Querier, uses []Use, id string, since time.Time) (string, error) {
	if len(uses) == 0 {
		return "", nil
	}
	parts := make([]string, len(uses))
	for i, u := range uses {
		parts[i] = fmt.Sprintf("SELECT '%s' WHERE EXISTS (SELECT 1 FROM %s WHERE %s = $1::text::%s AND created_at > $2::timestamptz)",
			u.Table, pgx.Identifier{u.Table}.Sanitize(), pgx.Identifier{u.Column}.Sanitize(), u.typed)
	}
	var table string
	err := q.QueryRow(ctx, strings.Join(parts, " UNION ALL ")+" LIMIT 1", id, since).Scan(&table)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("refguard: used since: %w", err)
	}
	return table, nil
}
