//go:build integration

package suiteschema_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/suiteschema"
	"github.com/LinearBits/linear-erp/internal/suites"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// scratchDatabase creates an empty database next to the integration one, so
// moving tables cannot disturb other packages' tests, and drops it after.
func scratchDatabase(t *testing.T, ctx context.Context) string {
	t.Helper()
	base := testutil.RequireIntegrationDB(t)
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	name := fmt.Sprintf("suiteschema_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Skipf("cannot create a scratch database (%v)", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

func tableSchema(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var schema string
	err := pool.QueryRow(ctx, `SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition`, table).Scan(&schema)
	if err != nil {
		t.Fatalf("locate %s: %v", table, err)
	}
	return schema
}

func crossSuiteKeyCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owners ownership.Map) int {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT rel.relname, ref.relname FROM pg_constraint c
		JOIN pg_class rel ON rel.oid = c.conrelid JOIN pg_class ref ON ref.oid = c.confrelid WHERE c.contype = 'f'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var table, refTable string
		if err := rows.Scan(&table, &refTable); err != nil {
			t.Fatal(err)
		}
		if owners.CrossSuite(table, refTable) {
			n++
		}
	}
	return n
}

// danglingPublicRefs lists the public.<name> references left in function
// bodies and trigger arguments whose relation now lives in a suite schema.
func danglingPublicRefs(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	refs, err := pool.Query(ctx, `
WITH refs AS (
  SELECT 'function ' || p.oid::regprocedure::text AS obj, m[1] AS name
  FROM pg_proc p
  JOIN pg_namespace n ON n.oid = p.pronamespace
  CROSS JOIN LATERAL regexp_matches(p.prosrc, '\mpublic\."?([a-z_][a-z0-9_]*)', 'g') m
  WHERE n.nspname = 'public' OR n.nspname = ANY ($1::text[])
  UNION ALL
  SELECT 'trigger ' || c.relname || '.' || t.tgname, m[1]
  FROM pg_trigger t
  JOIN pg_class c ON c.oid = t.tgrelid
  CROSS JOIN LATERAL regexp_matches(encode(t.tgargs, 'escape'), '\mpublic\."?([a-z_][a-z0-9_]*)', 'g') m
  WHERE NOT t.tgisinternal
)
SELECT DISTINCT r.obj || ': public.' || r.name || ' lives in ' || n.nspname
FROM refs r
JOIN pg_class c ON c.relname = r.name
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = ANY ($1::text[])
ORDER BY 1`, suites.Schemas())
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(refs, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type triggerState struct {
	oid        uint32
	enabled    string
	args       string
	constraint bool
}

func readTrigger(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table, name string) triggerState {
	t.Helper()
	var s triggerState
	if err := pool.QueryRow(ctx, `SELECT t.oid, t.tgenabled::text, encode(t.tgargs, 'escape'), t.tgconstraint <> 0
		FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid WHERE c.relname = $1 AND t.tgname = $2`, table, name).
		Scan(&s.oid, &s.enabled, &s.args, &s.constraint); err != nil {
		t.Fatalf("read trigger %s.%s: %v", table, name, err)
	}
	return s
}

// releaseAfterOneTimeout ends reader once a lock request on rel has waited
// and given up: the reconcile's first attempt hit lock_timeout, and its
// retry then finds the table free.
func releaseAfterOneTimeout(ctx context.Context, pool *pgxpool.Pool, reader pgx.Tx, rel uint32) error {
	waiting := func() (bool, error) {
		var w bool
		err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation = $1 AND NOT granted)`, rel).Scan(&w)
		return w, err
	}
	deadline := time.Now().Add(time.Minute)
	for _, want := range []bool{true, false} {
		for {
			w, err := waiting()
			if err != nil {
				_ = reader.Rollback(ctx)
				return err
			}
			if w == want {
				break
			}
			if time.Now().After(deadline) {
				_ = reader.Rollback(ctx)
				return fmt.Errorf("no lock wait on %d came and went", rel)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	return reader.Rollback(ctx)
}

// assertTempSchemaLast checks that no session can answer a definer function's
// question with a temporary table of its own: Postgres looks in pg_temp first
// unless the pin names it.
func assertTempSchemaLast(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var open string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(p.oid::regprocedure::text, ', ' ORDER BY 1), '')
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE p.prosecdef AND n.nspname NOT IN ('pg_catalog', 'information_schema')
		  AND NOT EXISTS (SELECT 1 FROM unnest(p.proconfig) cfg WHERE cfg ~ '^search_path=.*pg_temp"?$')`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != "" {
		t.Errorf("definer functions that read a caller's temporary tables: %s", open)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	workspace := uuid.NewString()
	for _, stmt := range []string{
		`CREATE TEMP TABLE tenants AS SELECT '` + workspace + `'::uuid AS id, now() AS deleted_at, 'organization'::text AS tenant_type, false AS is_system`,
		`CREATE TEMP TABLE workspace_deletions AS SELECT '` + workspace + `'::uuid AS tenant_id, 'erasing'::text AS status, false AS on_hold, now() - interval '1 day' AS erase_after`,
	} {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	var erasing bool
	if err := conn.QueryRow(ctx, `SELECT public.workspace_is_being_erased($1)`, workspace).Scan(&erasing); err != nil {
		t.Fatal(err)
	}
	if erasing {
		t.Error("temporary tables made a workspace look due to be erased")
	}
	if _, err := conn.Exec(ctx, `DROP TABLE pg_temp.tenants, pg_temp.workspace_deletions`); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileMovesEverySuiteAndBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	dsn := scratchDatabase(t, ctx)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners, err := ownership.Build(pluginkit.All())
	if err != nil {
		t.Fatal(err)
	}
	// Normalize to the public-schema baseline first (002_erp_enterprise_schema
	// creates tables directly in suite schemas), then verify an empty layout
	// reconcile is a no-op and sets search_path.
	if _, err := suiteschema.Reconcile(ctx, pool, suiteschema.Config{Layout: suiteschema.Layout{}, Owners: owners}); err != nil {
		t.Fatalf("normalize to public baseline: %v", err)
	}
	before := crossSuiteKeyCount(t, ctx, pool, owners)
	if before < 50 {
		t.Fatalf("expected the migrated schema to have many cross-suite keys, found %d", before)
	}

	// Default layout: nothing moves, the search_path is set for later moves.
	report, err := suiteschema.Reconcile(ctx, pool, suiteschema.Config{Layout: suiteschema.Layout{}, Owners: owners})
	if err != nil {
		t.Fatalf("reconcile none: %v", err)
	}
	if len(report.Moved) != 0 || !report.SearchPathSet {
		t.Fatalf("default layout must move nothing and set the search_path: %+v", report)
	}
	if got := tableSchema(t, ctx, pool, "sales"); got != "public" {
		t.Fatalf("sales in %s before any move", got)
	}

	// Triggers whose arguments name public.users: a plain one disabled, and a
	// constraint trigger set ENABLE ALWAYS next to it.
	var plainTable, plainFn string
	if err := pool.QueryRow(ctx, `SELECT c.relname, t.tgfoid::regproc::text FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE NOT t.tgisinternal AND t.tgconstraint = 0 AND position('users' IN encode(t.tgargs, 'escape')) > 0
		ORDER BY 1, 2 LIMIT 1`).Scan(&plainTable, &plainFn); err != nil {
		t.Fatalf("pick a trigger function naming users: %v", err)
	}
	const (
		plainName      = "suiteschema_probe_plain_trg"
		constraintName = "suiteschema_probe_constraint_trg"
	)
	quotedTable := pgx.Identifier{"public", plainTable}.Sanitize()
	for _, stmt := range []string{
		fmt.Sprintf("CREATE TRIGGER %s BEFORE INSERT ON %s FOR EACH ROW EXECUTE FUNCTION %s('public.users', 'id')",
			plainName, quotedTable, plainFn),
		fmt.Sprintf("ALTER TABLE %s DISABLE TRIGGER %s", quotedTable, pgx.Identifier{plainName}.Sanitize()),
		fmt.Sprintf("CREATE CONSTRAINT TRIGGER %s AFTER INSERT ON %s DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION %s('public.users', 'id')",
			constraintName, quotedTable, plainFn),
		fmt.Sprintf("ALTER TABLE %s ENABLE ALWAYS TRIGGER %s", quotedTable, constraintName),
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	plainBefore := readTrigger(t, ctx, pool, plainTable, plainName)

	// A long reader holds a table that moves. The reconcile gives up its lock
	// wait at lock_timeout, instead of queueing every later reader of the
	// table behind it, and its retry finds the table free.
	t.Setenv("MIGRATE_LOCK_TIMEOUT", "300ms")
	var salesOID uint32
	if err := pool.QueryRow(ctx, `SELECT 'public.sales'::regclass::oid`).Scan(&salesOID); err != nil {
		t.Fatal(err)
	}
	reader, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Exec(ctx, `LOCK TABLE public.sales IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	released := make(chan error, 1)
	go func() { released <- releaseAfterOneTimeout(ctx, pool, reader, salesOID) }()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	// Every suite out of public, cross-suite keys decoupled.
	all, err := suiteschema.ParseLayout("all")
	if err != nil {
		t.Fatal(err)
	}
	report, err = suiteschema.Reconcile(ctx, pool, suiteschema.Config{Layout: all, DecoupleFKs: true, Owners: owners, Logger: logger})
	if relErr := <-released; relErr != nil {
		t.Fatalf("reader: %v", relErr)
	}
	if err != nil {
		t.Fatalf("reconcile all: %v\n%s", err, logs.String())
	}
	if !strings.Contains(logs.String(), "retrying") || !strings.Contains(logs.String(), "55P03") {
		t.Fatalf("the reconcile must have hit lock_timeout once and retried; log:\n%s", logs.String())
	}
	t.Logf("reconcile log:\n%s", logs.String())
	if refs := danglingPublicRefs(t, ctx, pool); len(refs) > 0 {
		t.Fatalf("public.<name> left for relations in suite schemas:\n%s", strings.Join(refs, "\n"))
	}
	// Replaced in place (same oid: no drop, no ACCESS EXCLUSIVE window), state kept.
	plainAfter := readTrigger(t, ctx, pool, plainTable, plainName)
	if plainAfter.oid != plainBefore.oid || plainAfter.enabled != "D" || strings.Contains(plainAfter.args, "public.") {
		t.Fatalf("plain trigger %s.%s: before %+v, after %+v", plainTable, plainName, plainBefore, plainAfter)
	}
	if c := readTrigger(t, ctx, pool, plainTable, constraintName); !c.constraint || c.enabled != "A" || strings.Contains(c.args, "public.") || !strings.Contains(c.args, "users") {
		t.Fatalf("constraint trigger after the rewrite: %+v", c)
	}
	if len(report.Moved) < 200 || len(report.ForeignKeysDropped) != before {
		t.Fatalf("moved %d tables and dropped %d of %d keys", len(report.Moved), len(report.ForeignKeysDropped), before)
	}
	for table, want := range map[string]string{
		"sales": "commerce", "stock_movements": "supply", "journals": "finance", "employees": "people",
		"customers": "crm_ops", "documents": "crm_ops", "dashboards": "analytics", "workflow_secrets": "automation",
		"tenants": "kernel", "event_outbox": "kernel", "schema_migrations": "public", "suite_fk_archive": "public",
	} {
		if got := tableSchema(t, ctx, pool, table); got != want {
			t.Errorf("%s in %s, want %s", table, got, want)
		}
	}
	if n := crossSuiteKeyCount(t, ctx, pool, owners); n != 0 {
		t.Fatalf("%d cross-suite keys left after decoupling", n)
	}

	assertTempSchemaLast(t, ctx, pool)

	// A new session resolves unqualified names through the database search_path.
	fresh, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := fresh.QueryRow(ctx, `SELECT count(*) FROM sales s JOIN customers c ON c.id = s.customer_id JOIN tenants t ON t.id = s.tenant_id`).Scan(&count); err != nil {
		fresh.Close()
		t.Fatalf("unqualified cross-schema query after the move: %v", err)
	}

	// The entity API enforces a decoupled key: a write pointing at nothing is refused.
	guard := &refguard.Guard{TTL: time.Minute}
	guard.Bind(fresh)
	var table, column string
	if err := fresh.QueryRow(ctx, `SELECT table_name, substring(definition from 'FOREIGN KEY \(([a-z_]+)\)')
		FROM public.suite_fk_archive WHERE definition ~ '^FOREIGN KEY \([a-z_]+\) REFERENCES [a-z_.]+\(id\)' ORDER BY 1, 2 LIMIT 1`).Scan(&table, &column); err != nil {
		fresh.Close()
		t.Fatalf("pick a decoupled key: %v", err)
	}
	err = guard.CheckWrite(ctx, fresh, table, map[string]any{column: uuid.NewString()})
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Message != "a referenced record does not exist" {
		fresh.Close()
		t.Fatalf("CheckWrite(%s.%s → missing row) = %v, want the foreign-key conflict", table, column, err)
	}
	fresh.Close()

	// Idempotent.
	report, err = suiteschema.Reconcile(ctx, pool, suiteschema.Config{Layout: all, DecoupleFKs: true, Owners: owners})
	if err != nil || report.Changed() {
		t.Fatalf("a second reconcile must change nothing: %+v %v", report, err)
	}

	// Back to public, keys restored and validated.
	report, err = suiteschema.Reconcile(ctx, pool, suiteschema.Config{Layout: suiteschema.Layout{}, Owners: owners})
	if err != nil {
		t.Fatalf("reconcile back: %v", err)
	}
	if len(report.ForeignKeysRestored) != before || len(report.ForeignKeysNotValidated) != 0 {
		t.Fatalf("restored %d of %d keys, %d not validated", len(report.ForeignKeysRestored), before, len(report.ForeignKeysNotValidated))
	}
	for _, table := range []string{"sales", "employees", "tenants", "workflow_secrets"} {
		if got := tableSchema(t, ctx, pool, table); got != "public" {
			t.Errorf("%s still in %s after moving every suite back", table, got)
		}
	}
	if n := crossSuiteKeyCount(t, ctx, pool, owners); n != before {
		t.Fatalf("%d cross-suite keys after restore, want %d", n, before)
	}
	for _, schema := range suites.Schemas() {
		var tables int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace = to_regnamespace($1) AND relkind IN ('r', 'p')`, schema).Scan(&tables); err != nil {
			t.Fatal(err)
		}
		if tables != 0 {
			t.Errorf("schema %s still holds %d tables", schema, tables)
		}
	}
}
