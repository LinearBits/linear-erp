//go:build integration

package workspacedata_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// rowsPerTable is how many rows a filled workspace has in every table.
const rowsPerTable = 2

// filledStatuses are the states whose rows the database protects.
var filledStatuses = map[string]string{
	"journals.status":     "posted",
	"budgets.status":      "approved",
	"budget_lines.status": "approved",
	"is_encrypted":        "true",
}

type filledColumn struct {
	name, kind string
	refTable   string
	refColumn  string
	settable   bool
}

// filledDatabase is a database of its own in which a workspace can be given
// rows in every table of the suites, all of them pointing at each other as the
// keys say. It is thrown away with the test.
type filledDatabase struct {
	*pgxpool.Pool
	columns map[string][]filledColumn
	tables  []string // those with a tenant_id
	shared  []string // those of the host that workspace tables point at
}

func newFilledDatabase(t *testing.T, ctx context.Context) *filledDatabase {
	t.Helper()
	dsn := testutil.RequireIntegrationDB(t)
	name := fmt.Sprintf("lb_workspace_data_test_%d", time.Now().UnixNano())
	open := func(database string) *pgxpool.Pool {
		cfg, err := testutil.IntegrationPoolConfigForDatabase(dsn, database)
		require.NoError(t, err)
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		return pool
	}
	admin := open("postgres")
	_, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})
	db := &filledDatabase{Pool: open(name), columns: map[string][]filledColumn{}}
	require.NoError(t, testutil.MigrateDatabase(t, ctx, db.Pool))
	db.readTables(t, ctx)
	// The rows are made up from the column types. Which values a column allows is
	// not what these tests are about; which row points at which is.
	_, err = db.Exec(ctx, `
		DO $$ DECLARE k record; BEGIN
			FOR k IN SELECT conrelid::regclass AS t, conname FROM pg_constraint c JOIN pg_class r ON r.oid = c.conrelid
			          WHERE contype = 'c' AND r.relname <> 'workspace_deletions' AND r.relnamespace IN (SELECT oid FROM pg_namespace WHERE nspname !~ '^(pg_|information)')
			LOOP EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', k.t, k.conname); END LOOP;
		END $$`)
	require.NoError(t, err)
	return db
}

func (db *filledDatabase) readTables(t *testing.T, ctx context.Context) {
	t.Helper()
	rows, err := db.Query(ctx, `
		SELECT CASE WHEN n.nspname = 'erp' AND c.relname LIKE 'ml\_%' ESCAPE '\' THEN n.nspname || '.' || c.relname ELSE c.relname END,
		       a.attname, format_type(a.atttypid, NULL), a.attgenerated = '' AND a.attidentity = '',
		       COALESCE(rc.relname, ''), COALESCE(ra.attname, ''), n.nspname = ANY ($1)
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = ANY ($1 || ARRAY['public'])
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		  LEFT JOIN LATERAL (
		       SELECT k.confrelid, k.confkey[array_position(k.conkey, a.attnum)] AS refcol
		         FROM pg_constraint k WHERE k.conrelid = c.oid AND k.contype = 'f' AND a.attnum = ANY (k.conkey)
		        ORDER BY cardinality(k.conkey), k.conname LIMIT 1) f ON true
		  LEFT JOIN pg_class rc ON rc.oid = f.confrelid
		  LEFT JOIN pg_attribute ra ON ra.attrelid = f.confrelid AND ra.attnum = f.refcol
		 WHERE c.relkind IN ('r', 'p')
		 ORDER BY c.relname, a.attnum`, suites.Schemas())
	require.NoError(t, err)
	defer rows.Close()
	inSuite := map[string]bool{}
	for rows.Next() {
		var table string
		var col filledColumn
		var suite bool
		require.NoError(t, rows.Scan(&table, &col.name, &col.kind, &col.settable, &col.refTable, &col.refColumn, &suite))
		db.columns[table] = append(db.columns[table], col)
		inSuite[table] = suite
	}
	require.NoError(t, rows.Err())
	// Identify ERP-owned tenant tables in the unified `erp` schema via suite ownership.
	owners, err := suiteownership.Build(pluginkit.All())
	require.NoError(t, err)
	owned := map[string]bool{"tenants": true}
	for table, columns := range db.columns {
		for _, col := range columns {
			if (inSuite[table] || owners[table].Module != "") && col.name == "tenant_id" && table != "workspace_deletions" {
				db.tables = append(db.tables, table)
				owned[table] = true
			}
		}
	}
	require.Greater(t, len(db.tables), 250)
	seen := map[string]bool{}
	var follow func(table string)
	follow = func(table string) {
		for _, col := range db.columns[table] {
			if db.columns[col.refTable] != nil && !owned[col.refTable] && !seen[col.refTable] {
				seen[col.refTable] = true
				db.shared = append(db.shared, col.refTable)
				follow(col.refTable)
			}
		}
	}
	for table := range owned {
		follow(table)
	}
}

// value is what row k of a table holds in one column. A column that points
// elsewhere holds the value of row k there, so the keys hold in every table.
func (db *filledDatabase) value(tenantID, table string, col filledColumn, k int, depth int) any {
	if table == "tenants" && col.name == "id" {
		return tenantID
	}
	if text, ok := filledStatuses[table+"."+col.name]; ok {
		return text
	}
	if col.name == "tenant_id" {
		return tenantID
	}
	if col.refTable != "" && db.columns[col.refTable] == nil {
		return nil // a table of the host outside the ERP's search path
	}
	if col.refTable != "tenants" && slices.Contains(db.shared, table) && slices.Contains(db.tables, col.refTable) {
		return nil // a platform template's revision belongs to the platform's own workspace
	}
	if col.refTable != "" && depth < 20 {
		for _, target := range db.columns[col.refTable] {
			if target.name == col.refColumn {
				if target.name == col.name && table == col.refTable {
					break
				}
				return db.value(tenantID, col.refTable, target, k, depth+1)
			}
		}
	}
	own := uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "%s/%s/%s/%d", tenantID, table, col.name, k)).String()
	number := int(uuid.MustParse(own).ID()%30000) + 1
	// One day for the whole row: some tables refuse a range that ends before it starts.
	day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(uuid.NewSHA1(uuid.NameSpaceOID, fmt.Appendf(nil, "%s/%s/%d", tenantID, table, k)).ID()%2000))
	switch kind := strings.TrimSuffix(col.kind, "[]"); {
	case kind != col.kind:
		return []any{}
	case kind == "bytea":
		return "\\x" + strings.ReplaceAll(own, "-", "")
	case kind == "uuid":
		return own
	case kind == "boolean":
		return false
	case kind == "integer", kind == "bigint", kind == "smallint", kind == "real", kind == "double precision":
		return number
	case kind == "numeric":
		return k + 1
	case kind == "jsonb", kind == "json":
		return map[string]any{"note": "kept " + own, "api_key": "hidden " + own, "nested": []any{map[string]any{"clientSecret": "hidden " + own}}}
	case kind == "date":
		return day.Format("2006-01-02")
	case strings.HasPrefix(kind, "timestamp"):
		return day.Format(time.RFC3339)
	case strings.HasPrefix(kind, "time"):
		return "09:00:00"
	case kind == "interval":
		return "1 hour"
	case kind == "inet", kind == "cidr":
		return "10.0.0.1"
	case kind == "text", strings.HasPrefix(kind, "character"):
		return own
	}
	return nil
}

func (db *filledDatabase) row(tenantID, table string, k int) map[string]any {
	out := map[string]any{}
	for _, col := range db.columns[table] {
		if !col.settable || col.name == "deleted_at" {
			continue
		}
		if v := db.value(tenantID, table, col, k, 0); v != nil {
			out[col.name] = v
		}
	}
	return out
}

func sanitizeTable(name string) string {
	return pgx.Identifier(strings.Split(name, ".")).Sanitize()
}

func (db *filledDatabase) fill(t *testing.T, ctx context.Context, tenantID string, tables []string) {
	t.Helper()
	conn, err := db.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	// The rows of a circle cannot be written in an order the keys accept.
	_, err = conn.Exec(ctx, `SET session_replication_role = replica`)
	require.NoError(t, err)
	defer func() { _, _ = conn.Exec(context.Background(), `RESET session_replication_role`) }()
	for _, table := range tables {
		for k := range rowsPerTable {
			record := db.row(tenantID, table, k)
			columns := make([]string, 0, len(record))
			for name := range record {
				columns = append(columns, pgx.Identifier{name}.Sanitize())
			}
			raw, err := json.Marshal(record)
			require.NoError(t, err)
			list := strings.Join(columns, ", ")
			_, err = conn.Exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s (%[2]s) SELECT %[2]s FROM jsonb_populate_record(NULL::%[1]s, $1::jsonb)`, pgx.Identifier(strings.Split(table, ".")).Sanitize(), list), string(raw))
			// Some tables hold one row for the whole workspace.
			if err != nil && (k == 0 || !pgerr.IsUniqueViolation(err)) {
				t.Errorf("fill %s: %v", table, err)
			}
		}
	}
	require.False(t, t.Failed(), "a table could not be filled")
}

// addWorkspace makes an organization workspace with rows in every table.
func (db *filledDatabase) addWorkspace(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	tenantID := uuid.NewSHA1(uuid.NameSpaceDNS, []byte(name)).String()
	_, err := db.Exec(ctx, `INSERT INTO tenants (id, name, host, code, logo_url, settings) VALUES ($1, $2, $3, $2, 'https://files.test/logo.png', '{"theme":"blue"}')`,
		tenantID, name, name+".example.test")
	require.NoError(t, err)
	db.fill(t, ctx, tenantID, append(append([]string{}, db.shared...), db.tables...))
	return tenantID
}

// hostFingerprints says what the host's own tables hold, for every workspace.
func (db *filledDatabase) hostFingerprints(t *testing.T, ctx context.Context) map[string]string {
	t.Helper()
	require.Contains(t, db.shared, "modules")
	out := map[string]string{}
	for _, table := range db.shared {
		var print string
		require.NoError(t, db.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) || ':' || md5(COALESCE(string_agg(md5(x::text), '' ORDER BY md5(x::text)), '')) FROM %s x`,
			pgx.Identifier(strings.Split(table, ".")).Sanitize())).Scan(&print), table)
		out[table] = print
	}
	return out
}

// fingerprints says for every table what one workspace has in it.
func (db *filledDatabase) fingerprints(t *testing.T, ctx context.Context, tenantID string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range append([]string{"tenants"}, db.tables...) {
		scope := "tenant_id"
		if table == "tenants" {
			scope = "id"
		}
		var print string
		require.NoError(t, db.QueryRow(ctx, fmt.Sprintf(
			`SELECT count(*) || ':' || md5(COALESCE(string_agg(md5(x::text), '' ORDER BY md5(x::text)), '')) FROM %s x WHERE %s = $1`,
			pgx.Identifier(strings.Split(table, ".")).Sanitize(), scope), tenantID).Scan(&print), table)
		out[table] = print
	}
	return out
}
