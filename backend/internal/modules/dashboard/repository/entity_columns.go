package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

// EntityColumn is what a widget query needs to know about one column of an
// entity's table: its SQL type as Postgres names it ("numeric", "timestamp
// with time zone") and the category of that type in pg_type (N for numbers,
// S for text, D for dates and moments, U for uuid and JSON, A for arrays).
type EntityColumn struct {
	Type     string
	Category string
}

// Scalar reports a column holding one plain value per row. A JSON document,
// an array, a composite or a range is not one: it carries fields of its own
// that the role's field rules never saw.
func (c EntityColumn) Scalar() bool {
	if c.Type == "uuid" {
		return true
	}
	switch c.Category {
	case "S", "N", "B", "D", "E":
		return true
	}
	return false
}

// Number reports a column that can be added up.
func (c EntityColumn) Number() bool { return c.Category == "N" }

// Day reports a date or a moment, the columns a period or a day bucket reads.
func (c EntityColumn) Day() bool {
	switch c.Type {
	case "date", "timestamp with time zone", "timestamp without time zone":
		return true
	}
	return false
}

// EntityColumns are the columns of the entity's table, by name.
func (r *Repository) EntityColumns(ctx context.Context, entity string) (map[string]EntityColumn, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("dashboard repository: no database to read columns from")
	}
	schema, table, ok := entityregistry.GetTableRef(entitypolicy.NormalizeEntity(entity))
	if !ok || table == "" {
		return nil, fmt.Errorf("dashboard repository: no table for entity %q", entity)
	}
	if schema != "" && schema != "public" {
		table = schema + "." + table
	}
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	rows, err := postgres.Querier(ctx, r.pool).Query(ctx, `
		SELECT a.attname::text, format_type(a.atttypid, NULL), t.typcategory::text
		FROM pg_attribute a JOIN pg_type t ON t.oid = a.atttypid
		WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped`, table)
	if err != nil {
		return nil, fmt.Errorf("columns of %s: %w", table, err)
	}
	defer rows.Close()
	columns := map[string]EntityColumn{}
	for rows.Next() {
		var name string
		var column EntityColumn
		if err := rows.Scan(&name, &column.Type, &column.Category); err != nil {
			return nil, fmt.Errorf("columns of %s: %w", table, err)
		}
		columns[name] = column
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("columns of %s: %w", table, err)
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("columns of %s: the table has none", table)
	}
	return columns, nil
}
