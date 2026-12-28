package testutil

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"

	"github.com/LinearBits/linear-erp/internal/suites"
)

// IsSharedDevelopmentDatabaseDSN compares connection identity while ignoring
// credentials and non-routing query parameters. Localhost, loopback IPs, and
// local Unix sockets are treated as the same local PostgreSQL host.
func IsSharedDevelopmentDatabaseDSN(dsn string) (bool, error) {
	return dbsafety.IsSharedDevelopmentDSN(dsn)
}

// ValidateIntegrationDatabaseDSN rejects the shared development database and
// requires an unmistakably disposable database name.
func ValidateIntegrationDatabaseDSN(dsn string) error {
	return dbsafety.ValidateIntegrationDSN(dsn)
}

// IntegrationDatabaseURL returns INTEGRATION_DATABASE_URL, or "" when it is
// unset. There is deliberately no default: an unmigrated local database must
// never become a silent test target, and DATABASE_URL is ignored so a
// development DSN cannot either.
func IntegrationDatabaseURL() string {
	return dbsafety.IntegrationDatabaseURL()
}

// RequireIntegrationDB skips unless INTEGRATION_DATABASE_URL names a dedicated
// disposable database (and in short mode), and returns that DSN.
func RequireIntegrationDB(tb testing.TB) string {
	tb.Helper()
	if testing.Short() {
		tb.Skip("skipping integration test in short mode")
	}
	dbURL := IntegrationDatabaseURL()
	if dbURL == "" {
		tb.Skip("set INTEGRATION_DATABASE_URL to a dedicated disposable database")
	}
	if err := ValidateIntegrationDatabaseDSN(dbURL); err != nil {
		tb.Fatalf("unsafe INTEGRATION_DATABASE_URL: %v", err)
	}
	return dbURL
}

// newIntegrationPool opens a pool with the session defaults production pools
// set, above all repeatable read: at the server's read committed a concurrency
// test passes over a lock that does not hold in production.
func newIntegrationPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	// Inside a transaction the app's own pool answers on that transaction; this
	// plain one takes another connection. The default is one per processor, which
	// a few callers at once can use up while they wait for each other.
	cfg.MaxConns = max(cfg.MaxConns, 20)
	return pgxpool.NewWithConfig(ctx, cfg)
}

// OpenIntegrationPool connects to Postgres for integration tests and registers cleanup.
func OpenIntegrationPool(tb testing.TB, ctx context.Context) *pgxpool.Pool {
	tb.Helper()
	dbURL := RequireIntegrationDB(tb)
	pool, err := newIntegrationPool(ctx, dbURL)
	require.NoError(tb, err, "connect integration database")
	tb.Cleanup(pool.Close)
	return pool
}

// OpenReadCommittedIntegrationPool is OpenIntegrationPool at READ COMMITTED, for
// a test of a lock or claim in bare transactions. Production pools answer such a
// waiter with a serialization error, and the TxManager runs it again.
func OpenReadCommittedIntegrationPool(tb testing.TB, ctx context.Context) *pgxpool.Pool {
	tb.Helper()
	cfg, err := pgxpool.ParseConfig(RequireIntegrationDB(tb))
	require.NoError(tb, err, "parse integration database URL")
	db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = "read committed"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(tb, err, "connect integration database")
	tb.Cleanup(pool.Close)
	return pool
}

// IntegrationPoolConfigForDatabase derives a pool config from a validated
// integration DSN and pins the parsed database after all pgx overrides.
func IntegrationPoolConfigForDatabase(dsn, database string) (*pgxpool.Config, error) {
	cfg, err := dbsafety.ConfigForDatabase(dsn, database)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(database), "postgres") {
		db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	}
	return cfg, nil
}

// IntegrationRLSDatabaseURL returns the DSN for RLS integration tests.
// An explicit override must identify the same dedicated database as the admin DSN.
func IntegrationRLSDatabaseURL() (string, error) {
	adminURL := IntegrationDatabaseURL()
	if adminURL == "" {
		return "", errors.New("INTEGRATION_DATABASE_URL is not set")
	}
	if u := strings.TrimSpace(os.Getenv("INTEGRATION_RLS_DATABASE_URL")); u != "" {
		if err := dbsafety.ValidateRLSDSN(adminURL, u, "linearbits_rls_test"); err != nil {
			return "", err
		}
		return u, nil
	}
	derived, err := dbsafety.PostgresURLWithCredentials(adminURL, "linearbits_rls_test", "linearbits_rls_test")
	if err != nil {
		return "", err
	}
	if err := dbsafety.ValidateRLSDSN(adminURL, derived, "linearbits_rls_test"); err != nil {
		return "", err
	}
	return derived, nil
}

// rlsRoleAdvisoryLockKey serializes EnsureIntegrationRLSRole across test
// processes: `go test ./...` runs packages concurrently, and concurrent GRANT /
// ALTER DEFAULT PRIVILEGES on the same role fail with "tuple concurrently updated".
const rlsRoleAdvisoryLockKey int64 = 0x6c62726c73726f6c // "lbrlsrol"

// rlsRoleFullyGrantedSQL reports whether the role $2 already holds every
// privilege ensureIntegrationRole grants, so the catalog writes can be
// skipped. has_*_privilege with a privilege list means "any of", so each
// privilege is checked on its own.
const rlsRoleFullyGrantedSQL = `
	SELECT has_database_privilege($2::text, current_database(), 'CONNECT')
		AND NOT EXISTS (
			SELECT 1 FROM unnest($1::text[]) s
			WHERE to_regnamespace(s) IS NOT NULL
				AND NOT has_schema_privilege($2::text, s, 'USAGE'))
		AND NOT EXISTS (
			SELECT 1 FROM pg_class c
			WHERE c.relnamespace IN (SELECT to_regnamespace(s) FROM unnest($1::text[]) s)
				AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
				AND NOT (has_table_privilege($2::text, c.oid, 'SELECT')
					AND has_table_privilege($2::text, c.oid, 'INSERT')
					AND has_table_privilege($2::text, c.oid, 'UPDATE')
					AND has_table_privilege($2::text, c.oid, 'DELETE')))
		AND NOT EXISTS (
			SELECT 1 FROM pg_class c
			WHERE c.relnamespace IN (SELECT to_regnamespace(s) FROM unnest($1::text[]) s)
				AND c.relkind = 'S'
				AND NOT (has_sequence_privilege($2::text, c.oid, 'USAGE')
					AND has_sequence_privilege($2::text, c.oid, 'SELECT')))
		AND NOT EXISTS (
			SELECT 1 FROM pg_proc p
			WHERE p.pronamespace IN (SELECT to_regnamespace(s) FROM unnest($1::text[]) s)
				AND NOT has_function_privilege($2::text, p.oid, 'EXECUTE'))
		AND (
			SELECT count(DISTINCT d.defaclobjtype::text || a.privilege_type)
			FROM pg_default_acl d, aclexplode(d.defaclacl) a
			WHERE d.defaclnamespace = 'public'::regnamespace
				AND d.defaclrole = (SELECT oid FROM pg_roles WHERE rolname = current_user)
				AND a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $2::text)
				AND (d.defaclobjtype = 'r' AND a.privilege_type IN ('SELECT', 'INSERT', 'UPDATE', 'DELETE')
					OR d.defaclobjtype = 'S' AND a.privilege_type IN ('USAGE', 'SELECT'))
		) = 6`

// Integration test roles. linearbits_rls_test stands in for DATABASE_URL (a
// role subject to row-level security); linearbits_rls_bypass_test for
// RLS_BYPASS_DATABASE_URL (BYPASSRLS, never a superuser, the same DML).
const (
	rlsTestRole = "linearbits_rls_test"
	//nolint:gosec // G101: test database role name, not credentials.
	rlsBypassTestRole = "linearbits_rls_bypass_test"
)

// EnsureIntegrationRLSRole creates the non-superuser test role and grants schema
// access. It runs in one transaction holding a transaction-scoped advisory lock
// so concurrent test packages never race on the role's catalog rows.
func EnsureIntegrationRLSRole(tb testing.TB, admin *pgxpool.Pool) {
	tb.Helper()
	ensureIntegrationRole(tb, admin, rlsTestRole, false)
}

// EnsureIntegrationRLSBypassRole creates the BYPASSRLS test role that stands in
// for RLS_BYPASS_DATABASE_URL, with the same grants as linearbits_rls_test.
func EnsureIntegrationRLSBypassRole(tb testing.TB, admin *pgxpool.Pool) {
	tb.Helper()
	ensureIntegrationRole(tb, admin, rlsBypassTestRole, true)
}

func ensureIntegrationRole(tb testing.TB, admin *pgxpool.Pool, roleName string, bypassRLS bool) {
	tb.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	expectedConfig, err := pgx.ParseConfig(RequireIntegrationDB(tb))
	require.NoError(tb, err, "parse integration database URL")

	tx, err := admin.Begin(ctx)
	require.NoError(tb, err, "begin RLS test role setup")
	defer func() { _ = tx.Rollback(context.Background()) }()

	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, rlsRoleAdvisoryLockKey)
	require.NoError(tb, err, "lock RLS test role setup")

	var databaseName string
	err = tx.QueryRow(ctx, `SELECT current_database()`).Scan(&databaseName)
	require.NoError(tb, err, "resolve integration database name")
	if databaseName != expectedConfig.Database {
		tb.Fatalf("integration admin pool reached database %q, expected %q", databaseName, expectedConfig.Database)
	}
	// The password is the role name: these roles exist only in a disposable
	// integration database.
	attr := "NOBYPASSRLS"
	if bypassRLS {
		attr = "BYPASSRLS"
	}
	role := pgx.Identifier{roleName}.Sanitize()
	_, err = tx.Exec(ctx, `
		DO $$ BEGIN
			CREATE ROLE `+role+` NOSUPERUSER `+attr+` LOGIN PASSWORD '`+roleName+`';
			EXCEPTION WHEN duplicate_object THEN NULL;
		END $$`)
	require.NoError(tb, err, "create RLS test role "+roleName)
	var canLogin, superuser, hasBypass bool
	err = tx.QueryRow(ctx, `
		SELECT rolcanlogin, rolsuper, rolbypassrls
		FROM pg_roles
		WHERE rolname = $1`, roleName).Scan(&canLogin, &superuser, &hasBypass)
	require.NoError(tb, err, "inspect RLS test role "+roleName)
	if !canLogin || superuser || hasBypass != bypassRLS {
		tb.Fatalf("unsafe %s role attributes: login=%t superuser=%t bypassrls=%t", roleName, canLogin, superuser, hasBypass)
	}

	var granted bool
	schemas := append([]string{"public", "billing", "identity"}, suites.Schemas()...)
	err = tx.QueryRow(ctx, rlsRoleFullyGrantedSQL, schemas, roleName).Scan(&granted)
	require.NoError(tb, err, "inspect RLS test role privileges")
	if !granted {
		_, err = tx.Exec(ctx, `GRANT CONNECT ON DATABASE `+pgx.Identifier{databaseName}.Sanitize()+` TO `+role)
		require.NoError(tb, err, "grant RLS test role database access")
		// public, shared platform/identity schemas, and erp.
		for _, schema := range schemas {
			var exists bool
			require.NoError(tb, tx.QueryRow(ctx, `SELECT to_regnamespace($1) IS NOT NULL`, schema).Scan(&exists))
			if !exists {
				continue
			}
			s := pgx.Identifier{schema}.Sanitize()
			_, err = tx.Exec(ctx, `
			GRANT USAGE ON SCHEMA `+s+` TO `+role+`;
			GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA `+s+` TO `+role+`;
			GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA `+s+` TO `+role+`;
			GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA `+s+` TO `+role+`;
			ALTER DEFAULT PRIVILEGES IN SCHEMA `+s+` GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO `+role+`;
			ALTER DEFAULT PRIVILEGES IN SCHEMA `+s+` GRANT USAGE, SELECT ON SEQUENCES TO `+role)
			require.NoError(tb, err, "grant RLS test role privileges on "+schema)
		}
	}
	require.NoError(tb, tx.Commit(ctx), "commit RLS test role setup")
}

// OpenIntegrationRLSBypassPool connects as linearbits_rls_bypass_test, the
// BYPASSRLS stand-in for RLS_BYPASS_DATABASE_URL.
func OpenIntegrationRLSBypassPool(tb testing.TB, ctx context.Context) *pgxpool.Pool {
	tb.Helper()
	admin := OpenIntegrationPool(tb, ctx)
	EnsureIntegrationRLSBypassRole(tb, admin)
	adminURL := RequireIntegrationDB(tb)
	bypassURL, err := dbsafety.PostgresURLWithCredentials(adminURL, rlsBypassTestRole, rlsBypassTestRole)
	require.NoError(tb, err, "derive integration RLS bypass database URL")
	require.NoError(tb, dbsafety.ValidateRLSDSN(adminURL, bypassURL, rlsBypassTestRole), "validate integration RLS bypass database URL")
	pool, err := newIntegrationPool(ctx, bypassURL)
	require.NoError(tb, err, "connect integration RLS bypass database")
	tb.Cleanup(pool.Close)
	var currentUser string
	var superuser, bypassRLS bool
	err = pool.QueryRow(ctx, `
		SELECT current_user, rolsuper, rolbypassrls
		FROM pg_roles
		WHERE rolname = current_user`).Scan(&currentUser, &superuser, &bypassRLS)
	require.NoError(tb, err, "verify integration RLS bypass connection identity")
	if currentUser != rlsBypassTestRole || superuser || !bypassRLS {
		tb.Fatalf("unsafe integration RLS bypass connection: user=%q superuser=%t bypassrls=%t", currentUser, superuser, bypassRLS)
	}
	return pool
}

// OpenIntegrationRLSDBPool returns the ERP RLS pool wired as production wires
// it: tenant scopes on linearbits_rls_test, cross-tenant scopes on
// linearbits_rls_bypass_test.
func OpenIntegrationRLSDBPool(tb testing.TB, ctx context.Context) *db.RLSPool {
	tb.Helper()
	return db.NewRLSPool(OpenIntegrationRLSPool(tb, ctx), db.WithBypassPool(OpenIntegrationRLSBypassPool(tb, ctx)))
}

// OpenIntegrationRLSPool connects as linearbits_rls_test (subject to RLS policies).
func OpenIntegrationRLSPool(tb testing.TB, ctx context.Context) *pgxpool.Pool {
	tb.Helper()
	admin := OpenIntegrationPool(tb, ctx)
	EnsureIntegrationRLSRole(tb, admin)
	rlsURL, err := IntegrationRLSDatabaseURL()
	require.NoError(tb, err, "resolve integration RLS database")
	pool, err := newIntegrationPool(ctx, rlsURL)
	require.NoError(tb, err, "connect integration RLS database")
	tb.Cleanup(pool.Close)
	var currentUser, currentDatabase string
	var canLogin, superuser, bypassRLS bool
	err = pool.QueryRow(ctx, `
		SELECT current_user, current_database(), rolcanlogin, rolsuper, rolbypassrls
		FROM pg_roles
		WHERE rolname = current_user`).Scan(&currentUser, &currentDatabase, &canLogin, &superuser, &bypassRLS)
	require.NoError(tb, err, "verify integration RLS connection identity")
	adminConfig, err := pgx.ParseConfig(RequireIntegrationDB(tb))
	require.NoError(tb, err, "parse integration admin database URL")
	if currentUser != "linearbits_rls_test" || currentDatabase != adminConfig.Database || !canLogin || superuser || bypassRLS {
		tb.Fatalf(
			"unsafe integration RLS connection: user=%q database=%q login=%t superuser=%t bypassrls=%t",
			currentUser,
			currentDatabase,
			canLogin,
			superuser,
			bypassRLS,
		)
	}
	return pool
}

// DeleteLedger removes the journals and ledger lines matching where (a
// condition on the journals table, e.g. "company_id = $1") for test teardown.
// Posted lines are final (database triggers), so the triggers are disabled
// for this one transaction; the test database user is a superuser.
func DeleteLedger(ctx context.Context, db *pgxpool.Pool, where string, args ...any) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM transaction_ledgers WHERE journal_id IN (SELECT id FROM journals WHERE `+where+`)`, args...); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journals WHERE `+where, args...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
