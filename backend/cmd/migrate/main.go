// Command migrate applies the linear-pad migration tree (backend/db/migrations:
// Pad, Jobs and the ERP) with the shared engine, the same one the Pad API runs
// at boot, then reconciles the ERP suite layout.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"io/fs"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/migrate"
	"github.com/LinearBits/linear-bits/shared/migrate/basebootstrap"

	migrations "github.com/LinearBits/linear-erp/db/migrations"
	"github.com/LinearBits/linear-erp/internal/cli"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		ctx := logging.RootContext("cmd", "migrate")
		logging.InfraEvent(
			ctx, slog.LevelError, "cmd.migrate.exit_error",
			logging.ErrorAttr(err),
		)
		os.Exit(1)
	}
	ctx := logging.RootContext("cmd", "migrate")
	logging.InfraEvent(ctx, slog.LevelInfo, "cmd.migrate.success")
}

// checkArgs refuses a command line this command would misread before it
// touches anything; --dry-run is the only flag it takes.
func checkArgs() error {
	return cli.CheckArgs([]string{"--dry-run"}, nil)
}

func run() error {
	if err := checkArgs(); err != nil {
		return err
	}
	cfg, err := config.LoadMigrationConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if integrationMigrationGuardRequired() {
		if err := validateIntegrationMigrationTarget(cfg.OwnerDSN()); err != nil {
			return err
		}
	}
	logging.Configure(logging.Config{
		Level:         cfg.LogLevel,
		Service:       cfg.AppName,
		Env:           string(cfg.AppEnv),
		BuildSHA:      os.Getenv("BUILD_SHA"),
		InstanceID:    os.Getenv("INSTANCE_ID"),
		LocalDev:      cfg.AppEnv.IsDevelopment() && logging.ShouldUseColorForDevelopment(),
		ShrinkConsole: cfg.AppEnv.IsDevelopment() && cfg.LogDevConsoleShrink,
		AddSource:     cfg.AppEnv.IsDevelopment() || strings.ToLower(cfg.LogLevel) == "debug",
	})

	var migFS fs.FS
	if dir := strings.TrimSpace(cfg.MigrationsDir); dir != "" {
		migFS = os.DirFS(dir)
	} else if dir := config.FindMigrationsDir(""); dir != "" {
		diskFS := os.DirFS(dir)
		if _, err := fs.Stat(diskFS, "base/001_extensions_and_ledger.sql"); err != nil {
			migFS = migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{FS: diskFS})
		} else {
			migFS = diskFS
		}
	} else {
		migFS = migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{Module: "erp", FS: migrations.FS()})
	}
	tree := migrate.Tree(migFS)

	// One deadline covers the lock wait and every pending migration. A long
	// backfill has no statement timeout on purpose, so the deadline is generous
	// and MIGRATE_TIMEOUT (e.g. "2h") raises it.
	timeout := 30 * time.Minute
	if v := strings.TrimSpace(os.Getenv("MIGRATE_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return fmt.Errorf("MIGRATE_TIMEOUT must be a positive duration such as 45m, got %q", v)
		}
		timeout = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	poolCfg, err := pgxpool.ParseConfig(cfg.OwnerDSN())
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	if poolCfg.ConnConfig != nil {
		poolCfg.ConnConfig.Tracer = nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	if cli.HasArg("--dry-run") {
		return dryRun(ctx, pool, tree)
	}
	return tree.Migrate(ctx, pool, migrate.ApprovalFromEnv())
}

// dryRun lists the migrations a run would apply, changing nothing.
func dryRun(ctx context.Context, pool *pgxpool.Pool, tree *migrate.Runner) error {
	pending, err := pendingForDryRun(ctx, pool, tree)
	if err != nil {
		return err
	}
	lctx := logging.WithOperation(ctx, "migrate", "dry_run")
	logging.InfraEvent(lctx, slog.LevelInfo, "migrate.dry_run", slog.Int("pending", len(pending)))
	for _, version := range pending {
		fmt.Println(version)
	}
	return nil
}

// pendingForDryRun inspects the ledger when it exists, falling back to the
// full migration tree on a fresh database where the ledger table is missing
// (SQLSTATE 42P01).
func pendingForDryRun(ctx context.Context, pool *pgxpool.Pool, tree *migrate.Runner) ([]string, error) {
	status, err := tree.Inspect(ctx, pool)
	if err == nil {
		return status.Pending, nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42P01" {
		return nil, err
	}
	return tree.Versions()
}

func integrationMigrationGuardRequired() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MIGRATE_REQUIRE_INTEGRATION_DATABASE"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func validateIntegrationMigrationTarget(effectiveDSN string) error {
	requestedDSN := strings.TrimSpace(os.Getenv("INTEGRATION_DATABASE_URL"))
	if requestedDSN == "" {
		return fmt.Errorf("MIGRATE_REQUIRE_INTEGRATION_DATABASE requires INTEGRATION_DATABASE_URL")
	}
	if err := dbsafety.ValidateIntegrationDSN(requestedDSN); err != nil {
		return fmt.Errorf("unsafe INTEGRATION_DATABASE_URL: %w", err)
	}
	if err := dbsafety.ValidateIntegrationDSN(effectiveDSN); err != nil {
		return fmt.Errorf("unsafe effective migration database URL: %w", err)
	}
	same, err := dbsafety.SameDatabaseTarget(requestedDSN, effectiveDSN)
	if err != nil {
		return fmt.Errorf("compare requested and effective migration database targets: %w", err)
	}
	if !same {
		return fmt.Errorf("effective migration database does not match INTEGRATION_DATABASE_URL")
	}
	return nil
}
