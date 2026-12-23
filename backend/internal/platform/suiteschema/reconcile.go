package suiteschema

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/suites"
	ownership "github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-bits/shared/safe"
)

// lockKey serializes reconcilers across replicas booting together.
const lockKey int64 = 0x73756974657363 // "suitesc"

// reconcileAttempts bounds the retries of a reconcile that lost a lock race
// (lock_timeout or a deadlock). Each attempt rolls back whole, so a retry
// starts from the catalog as it is.
const reconcileAttempts = 4

// reconcileBackoff is the wait before the second attempt; it doubles after.
var reconcileBackoff = 500 * time.Millisecond

// Config is what Reconcile brings the database to.
type Config struct {
	Layout      Layout
	DecoupleFKs bool
	Owners      ownership.Map
	Logger      *slog.Logger
}

// Report lists what Reconcile changed.
type Report struct {
	SearchPathSet     bool
	Moved             []string // "table: from -> to"
	FunctionsRepinned []string
	// FunctionsUnqualified and TriggersUnqualified named a movable table as
	// public.<table> in text (a body, trigger arguments) and now name it
	// unqualified, so it resolves wherever the table lives.
	FunctionsUnqualified []string
	TriggersUnqualified  []string
	ForeignKeysDropped   []string // "table.constraint -> ref_table"
	ForeignKeysRestored  []string
	// ForeignKeysNotValidated were restored NOT VALID: rows written while they
	// were decoupled point at rows that no longer exist.
	ForeignKeysNotValidated []string
}

// Changed reports whether Reconcile changed anything.
func (r Report) Changed() bool {
	return len(r.Moved)+len(r.FunctionsRepinned)+len(r.FunctionsUnqualified)+len(r.TriggersUnqualified)+
		len(r.ForeignKeysDropped)+len(r.ForeignKeysRestored) > 0
}

// Reconcile brings the suite schemas, table locations, pinned functions and
// cross-suite foreign keys in line with cfg, in one transaction under an
// advisory lock. The 000255 migration must have run (it creates the schemas
// and public.suite_fk_archive). Lock waits are bounded like a migration's
// (MIGRATE_LOCK_TIMEOUT), and a transaction that times out on a lock or
// deadlocks is retried a few times before the error is returned.
func Reconcile(ctx context.Context, pool *pgxpool.Pool, cfg Config) (Report, error) {
	if pool == nil {
		return Report{}, errors.New("suiteschema: nil pool")
	}
	if cfg.Owners == nil {
		return Report{}, errors.New("suiteschema: no table ownership map")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	wait := reconcileBackoff
	for attempt := 1; ; attempt++ {
		report, err := reconcileOnce(ctx, pool, cfg, logger)
		if err == nil || attempt == reconcileAttempts || !lockConflict(err) {
			return report, err
		}
		logger.Warn("suiteschema: reconcile lost a lock race; retrying", "attempt", attempt, "wait", wait.String(), "error", err)
		if sleepErr := safe.SleepContext(ctx, wait); sleepErr != nil {
			return report, errors.Join(err, sleepErr)
		}
		wait *= 2
	}
}

// lockConflict reports a transaction lost to lock_timeout (55P03) or a
// deadlock (40P01): both leave nothing behind and may pass on a retry.
func lockConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "55P03" || pgErr.Code == "40P01")
}

// lockTimeout mirrors the migration runner's MIGRATE_LOCK_TIMEOUT (default
// 10s, 0 for none): reconcile runs right after the migrations, on the same
// tables, so it waits for a lock no longer than they do.
func lockTimeout() time.Duration {
	const def = 10 * time.Second
	raw := strings.TrimSpace(os.Getenv("MIGRATE_LOCK_TIMEOUT"))
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return def
	}
	return d
}

func reconcileOnce(ctx context.Context, pool *pgxpool.Pool, cfg Config, logger *slog.Logger) (Report, error) {
	var report Report
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return report, fmt.Errorf("suiteschema: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The advisory lock comes first and waits unbounded: a peer holding it is
	// the reconciler, whose own waits are bounded below, and a peer that gave
	// up here would fail its boot for no fault of its own.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockKey); err != nil {
		return report, fmt.Errorf("suiteschema: lock: %w", err)
	}
	// Moving a table, dropping a key or replacing a trigger queues an
	// exclusive lock behind any long transaction on that table, and every
	// reader queues behind it: give up and retry rather than stall them all.
	if timeout := lockTimeout(); timeout > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", timeout.Milliseconds())); err != nil {
			return report, fmt.Errorf("suiteschema: lock_timeout: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+suites.SearchPath()); err != nil {
		return report, fmt.Errorf("suiteschema: search_path: %w", err)
	}
	if err := ensureSchemas(ctx, tx); err != nil {
		return report, err
	}
	set, err := setDatabaseSearchPath(ctx, tx)
	if err != nil {
		if len(cfg.Layout) > 0 {
			return report, err
		}
		logger.Warn("suiteschema: database search_path not set; suite schemas stay unused until it is", "error", err)
	}
	report.SearchPathSet = set
	if report.FunctionsRepinned, err = repinFunctions(ctx, tx); err != nil {
		return report, err
	}
	if report.Moved, err = moveTables(ctx, tx, cfg); err != nil {
		return report, err
	}
	// Only a layout that moves tables needs the rewrite; with every table in
	// public the qualified names resolve, so the definitions stay as written.
	if len(cfg.Layout) > 0 {
		if report.FunctionsUnqualified, report.TriggersUnqualified, err = unqualifyReferences(ctx, tx, cfg.Owners); err != nil {
			return report, err
		}
	}
	if cfg.DecoupleFKs {
		report.ForeignKeysDropped, err = decoupleForeignKeys(ctx, tx, cfg.Owners)
	} else {
		report.ForeignKeysRestored, report.ForeignKeysNotValidated, err = restoreForeignKeys(ctx, tx)
	}
	if err != nil {
		return report, err
	}
	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf("suiteschema: commit: %w", err)
	}
	if report.Changed() {
		logger.Info("suiteschema: reconciled",
			"layout", cfg.Layout.String(),
			"decouple_fks", cfg.DecoupleFKs,
			"moved", len(report.Moved),
			"functions_repinned", len(report.FunctionsRepinned),
			"functions_unqualified", len(report.FunctionsUnqualified),
			"triggers_unqualified", len(report.TriggersUnqualified),
			"fks_dropped", len(report.ForeignKeysDropped),
			"fks_restored", len(report.ForeignKeysRestored),
			"fks_not_validated", report.ForeignKeysNotValidated,
		)
	}
	return report, nil
}

// ensureSchemas creates any missing suite schema and gives each the access
// public has: the same USAGE grantees, and the current role's default
// privileges, so a restricted runtime role reaches moved and future tables.
func ensureSchemas(ctx context.Context, tx pgx.Tx) error {
	for _, schema := range suites.Schemas() {
		if _, err := tx.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{schema}.Sanitize()); err != nil {
			return fmt.Errorf("suiteschema: create schema %s: %w", schema, err)
		}
	}
	grantees, err := collectStrings(ctx, tx, `
SELECT DISTINCT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE quote_ident(r.rolname) END
FROM pg_namespace n
CROSS JOIN LATERAL aclexplode(COALESCE(n.nspacl, acldefault('n', n.nspowner))) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE n.nspname = 'public' AND a.privilege_type = 'USAGE'`)
	if err != nil {
		return fmt.Errorf("suiteschema: read public grants: %w", err)
	}
	type defaultACL struct{ objType, privilege, grantee string }
	rows, err := tx.Query(ctx, `
SELECT d.defaclobjtype::text, a.privilege_type,
       CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE quote_ident(r.rolname) END
FROM pg_default_acl d
CROSS JOIN LATERAL aclexplode(d.defaclacl) a
LEFT JOIN pg_roles r ON r.oid = a.grantee
WHERE d.defaclnamespace = 'public'::regnamespace AND d.defaclrole = (SELECT oid FROM pg_roles WHERE rolname = current_user)`)
	if err != nil {
		return fmt.Errorf("suiteschema: read default privileges: %w", err)
	}
	var defaults []defaultACL
	for rows.Next() {
		var d defaultACL
		if err := rows.Scan(&d.objType, &d.privilege, &d.grantee); err != nil {
			rows.Close()
			return err
		}
		defaults = append(defaults, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	objects := map[string]string{"r": "TABLES", "S": "SEQUENCES", "f": "FUNCTIONS", "T": "TYPES"}
	for _, schema := range suites.Schemas() {
		quoted := pgx.Identifier{schema}.Sanitize()
		for _, grantee := range grantees {
			if _, err := tx.Exec(ctx, fmt.Sprintf("GRANT USAGE ON SCHEMA %s TO %s", quoted, grantee)); err != nil {
				return fmt.Errorf("suiteschema: grant usage on %s to %s: %w", schema, grantee, err)
			}
		}
		for _, d := range defaults {
			object, ok := objects[d.objType]
			if !ok {
				continue
			}
			stmt := fmt.Sprintf("ALTER DEFAULT PRIVILEGES IN SCHEMA %s GRANT %s ON %s TO %s", quoted, d.privilege, object, d.grantee)
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("suiteschema: %s: %w", stmt, err)
			}
		}
	}
	return nil
}

// setDatabaseSearchPath makes every new session of this database resolve
// unqualified names through public and then each suite schema. A savepoint
// keeps a refusal (not the database owner) from aborting the transaction.
func setDatabaseSearchPath(ctx context.Context, tx pgx.Tx) (bool, error) {
	settings, err := collectStrings(ctx, tx, `
SELECT cfg
FROM pg_db_role_setting s
JOIN pg_database d ON d.oid = s.setdatabase
CROSS JOIN LATERAL unnest(s.setconfig) cfg
WHERE d.datname = current_database() AND s.setrole = 0 AND cfg LIKE 'search_path=%'`)
	if err != nil {
		return false, fmt.Errorf("suiteschema: read database settings: %w", err)
	}
	for _, setting := range settings {
		if normalizePath(strings.TrimPrefix(setting, "search_path=")) == normalizePath(suites.SearchPath()) {
			return true, nil
		}
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT suiteschema_search_path"); err != nil {
		return false, err
	}
	stmt := fmt.Sprintf(`DO $$ BEGIN EXECUTE format('ALTER DATABASE %%I SET search_path TO %s', current_database()); END $$`, suites.SearchPath())
	if _, err := tx.Exec(ctx, stmt); err != nil {
		_, _ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT suiteschema_search_path")
		return false, fmt.Errorf("suiteschema: set database search_path (run migrations as the database owner): %w", err)
	}
	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT suiteschema_search_path"); err != nil {
		return false, err
	}
	return true, nil
}

// repinFunctions widens every function whose search_path is pinned to
// "pg_catalog, public" (SECURITY DEFINER helpers) to the suite schemas too, so
// the tables they read are found after a move. The schemas are writable only
// by their owner, so the pin stays safe.
func repinFunctions(ctx context.Context, tx pgx.Tx) ([]string, error) {
	// Postgres looks in a session's temporary tables first unless the pin names
	// them, so a caller could stand its own table in for one the function trusts.
	want := "pg_catalog, " + suites.SearchPath() + ", pg_temp"
	rows, err := tx.Query(ctx, `
SELECT p.oid::regprocedure::text, cfg
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
CROSS JOIN LATERAL unnest(p.proconfig) cfg
WHERE n.nspname = ANY ($1) AND cfg LIKE 'search_path=%'`, append([]string{"public"}, suites.Schemas()...))
	if err != nil {
		return nil, fmt.Errorf("suiteschema: list pinned functions: %w", err)
	}
	type fn struct{ signature, setting string }
	var fns []fn
	for rows.Next() {
		var f fn
		if err := rows.Scan(&f.signature, &f.setting); err != nil {
			rows.Close()
			return nil, err
		}
		fns = append(fns, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var changed []string
	for _, f := range fns {
		path := strings.TrimPrefix(f.setting, "search_path=")
		if normalizePath(path) == normalizePath(want) || !containsSchema(path, "public") {
			continue
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("ALTER FUNCTION %s SET search_path = %s", f.signature, want)); err != nil {
			return nil, fmt.Errorf("suiteschema: repin %s: %w", f.signature, err)
		}
		changed = append(changed, f.signature)
	}
	sort.Strings(changed)
	return changed, nil
}

func normalizePath(path string) string {
	parts := strings.Split(path, ",")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), `"`)
	}
	return strings.Join(parts, ",")
}

func containsSchema(path, schema string) bool {
	for _, p := range strings.Split(normalizePath(path), ",") {
		if p == schema {
			return true
		}
	}
	return false
}

// moveTables puts every owned table where the layout wants it, and moves a
// table left in a suite schema the layout no longer names (one a suite
// migration created) back to public.
func moveTables(ctx context.Context, tx pgx.Tx, cfg Config) ([]string, error) {
	locations, err := currentTables(ctx, tx)
	if err != nil {
		return nil, err
	}
	var moved []string
	move := func(table, from, to string) error {
		stmt := fmt.Sprintf("ALTER TABLE %s SET SCHEMA %s", pgx.Identifier{from, table}.Sanitize(), pgx.Identifier{to}.Sanitize())
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("suiteschema: move %s.%s to %s: %w", from, table, to, err)
		}
		moved = append(moved, fmt.Sprintf("%s: %s -> %s", table, from, to))
		return nil
	}
	owned := make(map[string]bool, len(cfg.Owners))
	tables := make([]string, 0, len(cfg.Owners))
	for table := range cfg.Owners {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		owned[table] = true
		if suites.IsPinnedPublicTable(table) {
			continue
		}
		from, ok := locations[table]
		if !ok {
			continue // not created yet (a later migration, or an optional suite)
		}
		to := cfg.Layout.SchemaFor(cfg.Owners[table].Suite)
		if from == to {
			continue
		}
		if err := move(table, from, to); err != nil {
			return nil, err
		}
	}
	// Unowned tables in a suite schema: created there by that suite's
	// migrations. They follow the suite back to public.
	for table, schema := range locations {
		if owned[table] || schema == "public" {
			continue
		}
		suite, ok := suiteOfSchema(schema)
		if !ok || cfg.Layout[suite] {
			continue
		}
		if err := move(table, schema, "public"); err != nil {
			return nil, err
		}
	}
	sort.Strings(moved)
	return moved, nil
}

func suiteOfSchema(schema string) (suites.SuiteID, bool) {
	for _, s := range suites.Catalog() {
		if s.Schema == schema {
			return s.ID, true
		}
	}
	return "", false
}

// currentTables maps each table in public or a suite schema to its schema.
// Partition children follow their parent, so only top-level tables count.
func currentTables(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `
SELECT c.relname, n.nspname
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND n.nspname = ANY ($1)`,
		append([]string{"public"}, suites.Schemas()...))
	if err != nil {
		return nil, fmt.Errorf("suiteschema: list tables: %w", err)
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var name, schema string
		if err := rows.Scan(&name, &schema); err != nil {
			return nil, err
		}
		if prev, dup := out[name]; dup {
			return nil, fmt.Errorf("suiteschema: table %q exists in both %s and %s", name, prev, schema)
		}
		out[name] = schema
	}
	return out, rows.Err()
}

func collectStrings(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
