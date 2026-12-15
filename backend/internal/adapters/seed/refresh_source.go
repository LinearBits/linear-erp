package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// pgRefreshSource reads a refresh's rows from a PostgreSQL database in a
// read-only session, with timestamps in UTC.
type pgRefreshSource struct {
	conn *pgx.Conn
}

// NewPGRefreshSource opens dsn read-only as a refresh source.
func NewPGRefreshSource(ctx context.Context, dsn string) (RefreshSource, func(), error) {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the refresh source: %w", err)
	}
	for _, stmt := range []string{
		"SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY",
		"SET TIME ZONE 'UTC'",
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			_ = conn.Close(ctx)
			return nil, nil, fmt.Errorf("refresh source: %s: %w", stmt, err)
		}
	}
	if err := RequireRLSBypassRole(ctx, conn); err != nil {
		_ = conn.Close(ctx)
		return nil, nil, fmt.Errorf("refresh source: %w", err)
	}
	return &pgRefreshSource{conn: conn}, func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}, nil
}

func (s *pgRefreshSource) TableColumns(ctx context.Context, table string) ([]string, error) {
	rows, err := s.conn.Query(ctx, `SELECT a.attname
		FROM pg_attribute a
		WHERE a.attrelid = to_regclass(quote_ident($1)) AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, table)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// refreshScopeSQL selects a file's rows: the tenant row itself; the tenant's
// users holding an active, undeleted role in the scope; a company's rows; or
// the tenant's rows (with no company when the same file exists per company).
// Soft-deleted rows come too: the refresh removes their bundle copies.
func refreshScopeSQL(scope RefreshScope) (string, []any) {
	table := quoteSeedIdent(scope.Table)
	key := quoteSeedIdent(scope.Key)
	var where string
	var args []any
	switch {
	case scope.Table == "tenants":
		where, args = "t.id::text = $1", []any{scope.TenantID}
	case scope.Table == "users":
		company := "company_id IS NULL"
		args = []any{scope.TenantID}
		if scope.CompanyID != "" {
			company = "company_id::text = $2"
			args = append(args, scope.CompanyID)
		}
		where = "t.tenant_id::text = $1 AND t.id::text IN (SELECT auth_user_id::text FROM user_roles WHERE tenant_id::text = $1 AND " +
			company + " AND deleted_at IS NULL AND is_active IS NOT FALSE)"
	case scope.CompanyID != "":
		where, args = "t.company_id::text = $1", []any{scope.CompanyID}
		if scope.HasTenant {
			where += " AND t.tenant_id::text = $2"
			args = append(args, scope.TenantID)
		}
	default:
		where, args = "t.tenant_id::text = $1", []any{scope.TenantID}
		if scope.TenantLevel {
			where += " AND t.company_id IS NULL"
		}
	}
	return fmt.Sprintf("SELECT to_jsonb(t)::text FROM %s t WHERE %s ORDER BY t.%s::text", table, where, key), args
}

func (s *pgRefreshSource) ScopeRows(ctx context.Context, scope RefreshScope) ([]map[string]any, error) {
	if scope.Table != "tenants" && scope.Table != "users" && !scope.HasTenant && scope.CompanyID == "" {
		return nil, fmt.Errorf("table %s has no tenant_id to scope a tenant file by", scope.Table)
	}
	query, args := refreshScopeSQL(scope)
	rows, err := s.conn.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	raws, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(raws))
	for _, raw := range raws {
		dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
		dec.UseNumber()
		var row map[string]any
		if err := dec.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// NewPGRefreshTarget opens dsn, a database on the current schema, read-only.
func NewPGRefreshTarget(ctx context.Context, dsn string) (RefreshTarget, func(), error) {
	source, closeFn, err := NewPGRefreshSource(ctx, dsn)
	if err != nil {
		return nil, nil, err
	}
	return source.(*pgRefreshSource), closeFn, nil
}

func (s *pgRefreshSource) TargetColumns(ctx context.Context, table string) (map[string]RefreshTargetColumn, error) {
	rows, err := s.conn.Query(ctx, `SELECT a.attname, a.attnotnull, COALESCE(pg_get_expr(d.adbin, d.adrelid), '')
		FROM pg_attribute a
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = to_regclass(quote_ident($1)) AND a.attnum > 0 AND NOT a.attisdropped`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]RefreshTargetColumn{}
	for rows.Next() {
		var name string
		var col RefreshTargetColumn
		if err := rows.Scan(&name, &col.NotNull, &col.Default); err != nil {
			return nil, err
		}
		out[name] = col
	}
	return out, rows.Err()
}

var refreshFKColumns = regexp.MustCompile(`(?i)^FOREIGN KEY \(([^)]*)\) REFERENCES ([^ (]+)`)

// refreshFKColumn is the one column of a key that is not its tenant or
// company scope, empty when there is not exactly one.
func refreshFKColumn(columns []string) string {
	var rest []string
	for _, c := range columns {
		c = strings.Trim(strings.TrimSpace(c), `"`)
		if c != "tenant_id" && c != "company_id" {
			rest = append(rest, c)
		}
	}
	if len(rest) != 1 {
		return ""
	}
	return rest[0]
}

func unqualifiedTable(name string) string {
	name = strings.Trim(name, `"`)
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return strings.Trim(name, `"`)
}

// ForeignKeys lists the schema's references, those the suite layout decoupled
// (public.suite_fk_archive) included.
func (s *pgRefreshSource) ForeignKeys(ctx context.Context) ([]RefreshForeignKey, error) {
	rows, err := s.conn.Query(ctx, `SELECT c.conrelid::regclass::text, pg_get_constraintdef(c.oid)
		FROM pg_constraint c WHERE c.contype = 'f'
		UNION ALL
		SELECT table_name, definition FROM public.suite_fk_archive
		WHERE to_regclass('public.suite_fk_archive') IS NOT NULL`)
	if err != nil {
		rows, err = s.conn.Query(ctx, `SELECT c.conrelid::regclass::text, pg_get_constraintdef(c.oid)
			FROM pg_constraint c WHERE c.contype = 'f'`)
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	var out []RefreshForeignKey
	for rows.Next() {
		var table, def string
		if err := rows.Scan(&table, &def); err != nil {
			return nil, err
		}
		m := refreshFKColumns.FindStringSubmatch(def)
		if m == nil {
			continue
		}
		col := refreshFKColumn(strings.Split(m[1], ","))
		if col == "" {
			continue
		}
		out = append(out, RefreshForeignKey{Table: unqualifiedTable(table), Column: col, RefTable: unqualifiedTable(m[2])})
	}
	return out, rows.Err()
}
