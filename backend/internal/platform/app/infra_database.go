package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-bits/shared/safe"
)

type databaseInfra struct {
	Primary     *pgxpool.Pool
	Read        *pgxpool.Pool
	Jobs        *pgxpool.Pool
	PrimaryPool dbpkg.Pool
	ReadPool    dbpkg.Pool
	JobsPool    dbpkg.Pool
	// Bypass is the RLS bypass pool cross-tenant work runs on (nil when none
	// is configured). OwnsBypass is false when it is Primary itself.
	Bypass     *pgxpool.Pool
	OwnsBypass bool
}

func (d *databaseInfra) closeBypass() {
	if d != nil && d.OwnsBypass && d.Bypass != nil {
		d.Bypass.Close()
	}
}

func buildDatabaseInfra(ctx context.Context, cfg platformcfg.Config) (*databaseInfra, error) {
	lctx := logging.WithOperation(ctx, "server", "database")
	primary, primaryPool, err := newPgxPool(ctx, cfg, cfg.DatabaseURL, cfg.DBMaxConns, "database")
	if err != nil {
		logging.LogInfraFailure(lctx, "infra.db.primary_pool_failed", "app.buildDatabaseInfra", "primary_pool", err)
		return nil, err
	}
	if err := checkRoleEnforcesRLS(ctx, primary, cfg.AppEnv); err != nil {
		primary.Close()
		logging.LogInfraFailure(lctx, "infra.db.role_bypasses_rls", "app.buildDatabaseInfra", "check_role", err)
		return nil, err
	}

	readDSN := cfg.DatabaseReadURL
	if readDSN == "" {
		readDSN = cfg.DatabaseURL
	}
	var read *pgxpool.Pool
	var readPool dbpkg.Pool
	if readDSN == cfg.DatabaseURL {
		read = primary
		readPool = primaryPool
	} else {
		read, readPool, err = newPgxPool(ctx, cfg, readDSN, cfg.DBMaxConns, "database-read")
		if err != nil {
			logging.LogInfraFailure(lctx, "infra.db.read_pool_failed", "app.buildDatabaseInfra", "read_pool", err)
			primary.Close()
			return nil, err
		}
		if err := checkRoleEnforcesRLS(ctx, read, cfg.AppEnv); err != nil {
			read.Close()
			primary.Close()
			logging.LogInfraFailure(lctx, "infra.db.role_bypasses_rls", "app.buildDatabaseInfra", "check_read_role", err)
			return nil, err
		}
	}

	jobsMax := cfg.DatabaseJobsMaxConns
	if jobsMax < 1 {
		jobsMax = 5
	}
	jobs, jobsPool, err := newPgxPool(ctx, cfg, cfg.DatabaseURL, jobsMax, "database-jobs")
	if err != nil {
		logging.LogInfraFailure(lctx, "infra.db.jobs_pool_failed", "app.buildDatabaseInfra", "jobs_pool", err)
		if read != primary {
			read.Close()
		}
		primary.Close()
		return nil, err
	}

	bypass, bypassPool, ownsBypass, err := buildBypassPool(ctx, cfg, primary, primaryPool)
	if err != nil {
		logging.LogInfraFailure(lctx, "infra.db.bypass_pool_failed", "app.buildDatabaseInfra", "bypass_pool", err)
		jobs.Close()
		if read != primary {
			read.Close()
		}
		primary.Close()
		return nil, err
	}

	return &databaseInfra{
		Primary:     primary,
		Read:        read,
		Jobs:        jobs,
		PrimaryPool: wrapAppPool(primaryPool, bypassPool),
		ReadPool:    wrapAppPool(readPool, bypassPool),
		JobsPool:    wrapAppPool(jobsPool, bypassPool),
		Bypass:      bypass,
		OwnsBypass:  ownsBypass,
	}, nil
}

// buildSharedDatabaseInfra wraps the host Linear Pad *pgxpool.Pool with ERP's
// circuit breaker and RLS pool wrapper so unified deployments open zero
// duplicate primary/read/jobs Postgres pools.
func buildSharedDatabaseInfra(ctx context.Context, cfg platformcfg.Config, shared *pgxpool.Pool) (*databaseInfra, error) {
	if err := checkRoleEnforcesRLS(ctx, shared, cfg.AppEnv); err != nil {
		logging.LogInfraFailure(logging.WithOperation(ctx, "server", "database"), "infra.db.role_bypasses_rls", "app.buildSharedDatabaseInfra", "check_role", err)
		return nil, err
	}
	level, err := sharedPoolIsolationLevel(ctx, shared)
	if err != nil {
		logging.LogInfraFailure(logging.WithOperation(ctx, "server", "database"), "infra.db.isolation_verify_failed", "app.buildSharedDatabaseInfra", "verify_isolation_level", err)
		return nil, fmt.Errorf("verify isolation level: %w", err)
	}
	loadUniqueIndexColumns(ctx, shared)

	dbCB := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             "shared-database",
		MaxFailures:      5,
		ResetTimeout:     30 * time.Second,
		HalfOpenMaxCalls: 1,
	})
	cbPool := dbpkg.NewPoolWithCircuitBreaker(shared, dbCB)
	cbPool.DefaultIsoLevel = level
	bypass, bypassPool, ownsBypass, err := buildBypassPool(ctx, cfg, shared, cbPool)
	if err != nil {
		logging.LogInfraFailure(logging.WithOperation(ctx, "server", "database"), "infra.db.bypass_pool_failed", "app.buildSharedDatabaseInfra", "bypass_pool", err)
		return nil, err
	}
	pool := wrapAppPool(cbPool, bypassPool)
	return &databaseInfra{
		Primary:     shared,
		Read:        shared,
		Jobs:        shared,
		PrimaryPool: pool,
		ReadPool:    pool,
		JobsPool:    pool,
		Bypass:      bypass,
		OwnsBypass:  ownsBypass,
	}, nil
}

// sharedPoolIsolationLevel reads the host pool's default isolation. ERP is
// built for REPEATABLE READ (its transaction helper retries the serialization
// failures that brings), so when the host defaults lower, the level returned
// here pins ERP's own transactions to REPEATABLE READ without changing the
// host's sessions. An empty level means the pool's default already suffices.
func sharedPoolIsolationLevel(ctx context.Context, shared *pgxpool.Pool) (pgx.TxIsoLevel, error) {
	var current string
	if err := shared.QueryRow(ctx, "SHOW transaction_isolation").Scan(&current); err != nil {
		return "", fmt.Errorf("query isolation level: %w", err)
	}
	lctx := logging.WithOperation(ctx, "server", "database")
	if current == "serializable" || current == "repeatable read" {
		logging.InfraEvent(lctx, slog.LevelInfo, "infra.db.isolation_level_verified", slog.String("isolation_level", current))
		return "", nil
	}
	logging.InfraEvent(lctx, slog.LevelInfo, "infra.db.isolation_level_pinned",
		slog.String("pool_default", current),
		slog.String("erp_transactions", string(pgx.RepeatableRead)),
	)
	return pgx.RepeatableRead, nil
}

// checkRoleEnforcesRLS refuses a server role that row-level security does not
// apply to: tenant isolation rests on FORCE ROW LEVEL SECURITY, which a
// superuser or BYPASSRLS role ignores. Staging and production fail; a local
// environment is warned (developers often connect as postgres).
func checkRoleEnforcesRLS(ctx context.Context, pool *pgxpool.Pool, env platformcfg.Env) error {
	var role string
	var superuser, bypassRLS bool
	if err := pool.QueryRow(ctx,
		`SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&role, &superuser, &bypassRLS); err != nil {
		return fmt.Errorf("inspect database role: %w", err)
	}
	if !superuser && !bypassRLS {
		return nil
	}
	err := fmt.Errorf("DATABASE_URL connects as %q, which bypasses row-level security (superuser=%t, bypassrls=%t); "+
		"connect the server as a role without either, and give migrations, seeding and backups the owner through OWNER_DATABASE_URL", role, superuser, bypassRLS)
	if env.IsProductionLike() {
		return err
	}
	logging.LogInfraWarning(ctx, "infra.db.role_bypasses_rls", "app.checkRoleEnforcesRLS", "check_role", err)
	return nil
}

// buildBypassPool opens the pool cross-tenant work runs on (RLS_BYPASS_DATABASE_URL).
// tenant_isolation honours no session setting, so a scope that needs every
// tenant's rows must connect as a role with BYPASSRLS. Outside production-like
// environments, an unset URL falls back to the primary pool when its own role
// already bypasses row-level security (a local superuser); otherwise
// cross-tenant work fails with dbpkg.ErrNoBypassPool rather than reading
// nothing. Staging and production refuse to start without it.
func buildBypassPool(ctx context.Context, cfg platformcfg.Config, primary *pgxpool.Pool, primaryPool dbpkg.Pool) (*pgxpool.Pool, dbpkg.Pool, bool, error) {
	lctx := logging.WithOperation(ctx, "server", "database")
	dsn := strings.TrimSpace(cfg.RLSBypassDatabaseURL)
	if dsn == "" {
		if cfg.AppEnv.IsProductionLike() {
			return nil, nil, false, fmt.Errorf("RLS_BYPASS_DATABASE_URL is required in %s: cross-tenant jobs connect as a LOGIN NOSUPERUSER BYPASSRLS role, since tenant isolation honours no session setting", cfg.AppEnv)
		}
		role, err := inspectRole(ctx, primary)
		if err != nil {
			return nil, nil, false, err
		}
		if role.bypassesRLS() {
			logging.InfraEvent(lctx, slog.LevelInfo, "infra.db.bypass_pool_is_primary", slog.String("role", role.name))
			return primary, primaryPool, false, nil
		}
		logging.InfraEvent(lctx, slog.LevelWarn, "infra.db.bypass_pool_missing",
			slog.String("detail", "RLS_BYPASS_DATABASE_URL is unset and DATABASE_URL's role is subject to row-level security: cross-tenant jobs and platform operators will fail"))
		return nil, nil, false, nil
	}
	maxConns := cfg.RLSBypassDBMaxConns
	if maxConns < 1 {
		maxConns = 5
	}
	bypass, bypassPool, err := newPgxPool(ctx, cfg, dsn, maxConns, "database-bypass")
	if err != nil {
		return nil, nil, false, err
	}
	if err := checkBypassRole(ctx, bypass, cfg.AppEnv); err != nil {
		bypass.Close()
		return nil, nil, false, err
	}
	if err := checkSameDatabase(ctx, primary, bypass); err != nil {
		bypass.Close()
		return nil, nil, false, err
	}
	level, err := sharedPoolIsolationLevel(ctx, bypass)
	if err != nil {
		bypass.Close()
		return nil, nil, false, fmt.Errorf("verify bypass pool isolation level: %w", err)
	}
	if cb, ok := bypassPool.(*dbpkg.PoolWithCircuitBreaker); ok {
		cb.DefaultIsoLevel = level
	}
	return bypass, bypassPool, true, nil
}

type dbRole struct {
	name                 string
	superuser, bypassRLS bool
}

func (r dbRole) bypassesRLS() bool { return r.superuser || r.bypassRLS }

func inspectRole(ctx context.Context, pool *pgxpool.Pool) (dbRole, error) {
	var r dbRole
	if err := pool.QueryRow(ctx,
		`SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&r.name, &r.superuser, &r.bypassRLS); err != nil {
		return dbRole{}, fmt.Errorf("inspect database role: %w", err)
	}
	return r, nil
}

// checkBypassRole requires RLS_BYPASS_DATABASE_URL's role to bypass row-level
// security (else every cross-tenant read would match nothing), and outside
// local environments not to be a superuser: it runs DML for platform jobs and
// needs no other power.
func checkBypassRole(ctx context.Context, pool *pgxpool.Pool, env platformcfg.Env) error {
	role, err := inspectRole(ctx, pool)
	if err != nil {
		return err
	}
	if !role.bypassesRLS() {
		return fmt.Errorf("RLS_BYPASS_DATABASE_URL connects as %q, which does not bypass row-level security; as a superuser run ALTER ROLE %s BYPASSRLS", role.name, pgx.Identifier{role.name}.Sanitize())
	}
	if role.superuser {
		err := fmt.Errorf("RLS_BYPASS_DATABASE_URL connects as %q, a superuser; use a LOGIN NOSUPERUSER BYPASSRLS role granted DML only", role.name)
		if env.IsProductionLike() {
			return err
		}
		logging.LogInfraWarning(ctx, "infra.db.bypass_role_superuser", "app.checkBypassRole", "check_role", err)
	}
	return nil
}

// checkSameDatabase refuses a bypass pool that reaches another database than
// the primary: the outbox, scheduler, retention sweeps and platform console
// would act on that copy and report success. The database's name and oid and
// the server's start time identify it across hosts, proxies and private
// addresses.
func checkSameDatabase(ctx context.Context, primary, bypass *pgxpool.Pool) error {
	const identity = `SELECT current_database() || '/' || d.oid::text || '@' || pg_postmaster_start_time()::text
		FROM pg_database d WHERE d.datname = current_database()`
	var want, got string
	if err := primary.QueryRow(ctx, identity).Scan(&want); err != nil {
		return fmt.Errorf("DATABASE_URL: identify database: %w", err)
	}
	if err := bypass.QueryRow(ctx, identity).Scan(&got); err != nil {
		return fmt.Errorf("RLS_BYPASS_DATABASE_URL: identify database: %w", err)
	}
	if want != got {
		return fmt.Errorf("RLS_BYPASS_DATABASE_URL reaches %s, but DATABASE_URL reaches %s: both must name the same database", got, want)
	}
	return nil
}

// wrapAppPool applies RLS session GUCs on autocommit paths and sends
// cross-tenant scopes to bypass (nil: they fail with dbpkg.ErrNoBypassPool).
func wrapAppPool(pool, bypass dbpkg.Pool) dbpkg.Pool {
	if bypass == nil {
		return dbpkg.NewRLSPool(pool)
	}
	return dbpkg.NewRLSPool(pool, dbpkg.WithBypassPool(bypass))
}

// Pool sizing (env vars → pgxpool.Config; defaults in config/config_raw.go):
//   - DB_MAX_CONNS / DB_MIN_CONNS: primary + read-replica pool bounds.
//   - DB_MAX_CONN_LIFETIME_MINUTES / DB_MAX_CONN_IDLE_TIME_MINUTES: connection recycling.
//   - DB_CONNECT_TIMEOUT_SECONDS: dial + handshake bound for every new connection.
//   - DATABASE_JOBS_MAX_CONNS: dedicated jobs/outbox pool, kept small to isolate batch work.
//   - DB_STATEMENT_TIMEOUT_MS: server-side statement_timeout on every connection (db/runtime_params.go).
func logPoolFailure(ctx context.Context, event, step, pool string, err error) {
	logging.InfraEvent(
		logging.WithOperation(ctx, "server", "database"),
		slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String("pool", pool),
		slog.String(logging.FieldFailureLocation, "app.newPgxPool"),
		slog.String(logging.FieldFailureStep, step),
	)
}

func newPgxPool(
	ctx context.Context,
	cfg platformcfg.Config,
	dsn string,
	maxConns int32,
	breakerName string,
) (*pgxpool.Pool, dbpkg.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		logPoolFailure(ctx, "infra.db.pool_config_parse_failed", "parse_config", breakerName, err)
		return nil, nil, fmt.Errorf("parse db config: %w", err)
	}
	poolCfg.MaxConns = maxConns
	poolCfg.MinConns = cfg.DBMinConns
	if breakerName == "database-jobs" || breakerName == "database-bypass" {
		poolCfg.MinConns = 0
	}
	poolCfg.MaxConnLifetime = cfg.DBMaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.DBMaxConnIdleTime
	if cfg.DBHealthCheckPeriod > 0 {
		poolCfg.HealthCheckPeriod = cfg.DBHealthCheckPeriod
	}
	if poolCfg.ConnConfig != nil {
		if poolCfg.ConnConfig.StatementCacheCapacity <= 0 {
			poolCfg.ConnConfig.StatementCacheCapacity = 256
		}
		if poolCfg.ConnConfig.ConnectTimeout == 0 {
			poolCfg.ConnConfig.ConnectTimeout = cfg.DBConnectTimeout
		}
		if poolCfg.ConnConfig.RuntimeParams == nil {
			poolCfg.ConnConfig.RuntimeParams = map[string]string{}
		}
		dbpkg.ApplyDefaultRuntimeParams(poolCfg.ConnConfig.RuntimeParams, cfg.DBStatementTimeoutMs)
	}

	db, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		logPoolFailure(ctx, "infra.db.pool_init_failed", "new_with_config", breakerName, err)
		return nil, nil, fmt.Errorf("init pgx pool: %w", err)
	}
	pingErr := resilience.Retry(ctx, resilience.RetryConfig{
		MaxAttempts: 5,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    10 * time.Second,
	}, func(ctx context.Context) error { return db.Ping(ctx) })
	if pingErr != nil {
		db.Close()
		logPoolFailure(ctx, "infra.db.pool_ping_failed", "ping", breakerName, pingErr)
		return nil, nil, fmt.Errorf("ping database: %w", pingErr)
	}

	if breakerName == "database" {
		if err := verifyIsolationLevel(ctx, db); err != nil {
			db.Close()
			logPoolFailure(ctx, "infra.db.isolation_verify_failed", "verify_isolation_level", breakerName, err)
			return nil, nil, fmt.Errorf("verify isolation level: %w", err)
		}
		warmupPool(ctx, db, int(cfg.DBMinConns))
		loadUniqueIndexColumns(ctx, db)
	}

	observability.RegisterPoolMetrics(context.WithoutCancel(ctx), db)
	stat := db.Stat()
	lctx := logging.WithOperation(ctx, "server", "database")
	logging.InfraEvent(
		lctx, slog.LevelInfo, "infra.db.pool_initialized",
		slog.String("pool", breakerName),
		slog.Int64("total_conns", int64(stat.TotalConns())),
		slog.Int64("idle_conns", int64(stat.IdleConns())),
		slog.Int64("max_conns", int64(stat.MaxConns())),
	)

	dbCB := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             breakerName,
		MaxFailures:      5,
		ResetTimeout:     30 * time.Second,
		HalfOpenMaxCalls: 1,
	})
	return db, dbpkg.NewPoolWithCircuitBreaker(db, dbCB), nil
}

// warmupPool proactively opens minConns connections so the first burst of
// requests doesn't pay connection-establishment latency.
func warmupPool(ctx context.Context, pool *pgxpool.Pool, minConns int) {
	if minConns <= 0 {
		return
	}
	start := time.Now()
	conns := make([]*pgxpool.Conn, 0, minConns)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < minConns; i++ {
		safe.GoWG(ctx, &wg, "erp.db.pool_warmup", func(ctx context.Context) {
			conn, err := pool.Acquire(ctx)
			if err != nil {
				wctx := logging.WithOperation(ctx, "server", "database")
				logging.InfraEvent(
					wctx, slog.LevelWarn, "infra.db.pool_warmup_acquire_failed",
					logging.ErrorAttr(err),
				)
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
		})
	}
	wg.Wait()

	for _, conn := range conns {
		conn.Release()
	}
	wctx := logging.WithOperation(ctx, "server", "database")
	logging.InfraEvent(
		wctx, slog.LevelInfo, "infra.db.pool_warmup_complete",
		slog.Int("requested", minConns),
		slog.Int("acquired", len(conns)),
		slog.String("elapsed", time.Since(start).String()),
	)
}

func verifyIsolationLevel(ctx context.Context, db *pgxpool.Pool) error {
	var isolationLevel string
	err := db.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolationLevel)
	if err != nil {
		logging.LogInfraFailure(logging.WithOperation(ctx, "server", "database"), "infra.db.isolation_query_failed", "app.verifyIsolationLevel", "query_isolation_level", err)
		return fmt.Errorf("query isolation level: %w", err)
	}

	expectedLevels := map[string]bool{
		"serializable":    true,
		"repeatable read": true,
	}

	lctx := logging.WithOperation(ctx, "server", "database")
	logging.InfraEvent(
		lctx, slog.LevelInfo, "infra.db.isolation_level_verified",
		slog.String("isolation_level", isolationLevel),
	)

	if !expectedLevels[isolationLevel] {
		logging.InfraEvent(
			lctx, slog.LevelWarn, "infra.db.isolation_level_degraded",
			slog.String("isolation_level", isolationLevel),
			slog.String("detail", "workflow execution may experience race conditions; recommend 'repeatable read' or higher"),
		)
	}
	return nil
}

// loadUniqueIndexColumns teaches the error mapper which columns each unique
// index covers, so a duplicate names its field ("a brand with this code
// already exists") and the form can mark it. Best effort: without it a
// duplicate still answers 409 with a plain sentence.
func loadUniqueIndexColumns(ctx context.Context, pool *pgxpool.Pool) {
	// Cross-suite foreign keys decoupled by the suite layout are checked by the
	// entity API from now on (internal/platform/refguard). Bound before the
	// best-effort load below: an unbound guard would enforce nothing for the
	// life of the process, while a bound one that cannot read its keys fails
	// the write or delete instead.
	refguard.Default().Bind(pool)
	rows, err := pool.Query(ctx, apperr.UniqueIndexColumnsQuery)
	if err != nil {
		logging.InfraEvent(logging.WithOperation(ctx, "server", "database"), slog.LevelWarn,
			"infra.db.unique_index_columns_failed", logging.ErrorAttr(err))
		return
	}
	defer rows.Close()
	m := map[string][]string{}
	for rows.Next() {
		var name string
		var cols []string
		if err := rows.Scan(&name, &cols); err != nil {
			logging.InfraEvent(logging.WithOperation(ctx, "server", "database"), slog.LevelWarn,
				"infra.db.unique_index_columns_scan_failed", logging.ErrorAttr(err))
			continue
		}
		m[name] = cols
	}
	if err := rows.Err(); err != nil {
		logging.InfraEvent(logging.WithOperation(ctx, "server", "database"), slog.LevelWarn,
			"infra.db.unique_index_columns_rows_failed", logging.ErrorAttr(err))
		return
	}
	apperr.SetUniqueIndexColumns(m)
}
