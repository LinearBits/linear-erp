package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/seed"
	"github.com/LinearBits/linear-erp/internal/cli"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	platformdb "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		ctx := logging.RootContext("cmd", "seed")
		logging.InfraEvent(
			ctx, slog.LevelError, "cmd.seed.exit_error",
			logging.ErrorAttr(err),
		)
		os.Exit(1)
	}
}

// seedFlags are the arguments this command takes. Any other stops it before
// it opens the database: ignored, "--dryrun" for "--dry-run" would take the
// backup and seed for real.
var seedFlags = []string{
	"validate", "--validate", "validate-all", "--validate-all",
	"--dry-run", "--skip-validate", "--no-backup", "--no-strict", "--post-only",
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "refresh" {
		return refresh(os.Args[2:], os.Stdout)
	}
	if err := cli.CheckArgs(seedFlags, nil); err != nil {
		return err
	}
	if cli.HasArg("validate") || cli.HasArg("--validate") || cli.HasArg("validate-all") || cli.HasArg("--validate-all") {
		return validate()
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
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

	dryRun := cli.HasArg("--dry-run")
	skipValidate := cli.HasArg("--skip-validate") || os.Getenv("SEED_SKIP_VALIDATE") == "1"
	skipBackup := cli.HasArg("--no-backup") || os.Getenv("SEED_SKIP_BACKUP") == "1"
	doBackup := !skipBackup
	secretsRequired := seed.SecretsRequired()

	if skipValidate && secretsRequired {
		return fmt.Errorf(
			"--skip-validate is not allowed when deploy-grade secrets are required (APP_ENV staging/production/prod)",
		)
	}
	if cli.HasArg("--no-strict") || os.Getenv("SEED_STRICT") == "0" {
		return fmt.Errorf("seed always fails on the first bad row; --no-strict and SEED_STRICT=0 are not supported")
	}

	profile := seed.ResolveProfile()
	if err := seed.CheckProfileAllowed(profile); err != nil {
		return err
	}

	if skipValidate {
		wctx := logging.RootContext("cmd", "seed")
		logging.InfraEvent(
			wctx, slog.LevelWarn, "cmd.seed.validate_bypass",
			slog.String("flag", "--skip-validate"),
			slog.String("env", "SEED_SKIP_VALIDATE"),
		)
	}

	seedTimeout := 90 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("SEED_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			seedTimeout = d
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), seedTimeout)
	defer cancel()

	poolConfig, err := pgxpool.ParseConfig(cfg.OwnerDSN())
	if err != nil {
		return fmt.Errorf("configure seed database: %w", err)
	}
	platformdb.ApplyDefaultRuntimeParams(poolConfig.ConnConfig.RuntimeParams, cfg.DBStatementTimeoutMs)
	db, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()

	// Backup before seeding by default (--no-backup or SEED_SKIP_BACKUP=1 to skip).
	if !dryRun && doBackup {
		if err := runPgDump(ctx, cfg.OwnerDSN(), db); err != nil {
			return fmt.Errorf("backup before seed: %w", err)
		}
	}

	// Advisory lock prevents concurrent seed runs (avoids data corruption).
	// Lock/unlock must happen on the same DB session.
	var seedLockConn *pgxpool.Conn
	if !dryRun {
		const seedLockID = 0x53454544 // "SEED" in hex
		seedLockConn, err = db.Acquire(ctx)
		if err != nil {
			return fmt.Errorf("acquire lock connection: %w", err)
		}
		_, err = seedLockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", seedLockID)
		if err != nil {
			seedLockConn.Release()
			return fmt.Errorf("acquire seed lock: %w (another seed may be running)", err)
		}
		defer func() {
			_, _ = seedLockConn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", seedLockID)
			seedLockConn.Release()
		}()
	}

	seedDataDir := cfg.SeedDataDir
	if !skipValidate {
		if err := seed.ValidateSeedFiles(seedDataDir, profile); err != nil {
			return fmt.Errorf("seed pre-validation failed: %w", err)
		}
		pctx := logging.WithOperation(ctx, "cmd", "seed")
		logging.InfraEvent(
			pctx, slog.LevelInfo, "cmd.seed.prevalidate_done",
			slog.String("profile", profile),
		)
	}
	var userCount, moduleCount int
	var checksum string
	if !dryRun {
		userCount, moduleCount, err = seed.CountSeedRecords(seedDataDir, profile)
		if err != nil {
			return fmt.Errorf("count seed records: %w", err)
		}
		checksum, err = seed.ComputeSeedFilesChecksum(seedDataDir, profile)
		if err != nil {
			return fmt.Errorf("checksum seed files: %w", err)
		}
	}
	seeder := seed.NewSeeder(db, profile)
	seeder.DryRun = dryRun
	_ = os.Setenv("SEED_STRICT", "1")
	postOnly := cli.HasArg("--post-only") || os.Getenv("SEED_POST_ONLY") == "1"
	if !postOnly {
		if err := seeder.Run(ctx); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	} else {
		pctx := logging.WithOperation(ctx, "cmd", "seed")
		logging.InfraEvent(pctx, slog.LevelInfo, "cmd.seed.post_only", slog.String("profile", profile))
	}

	if !dryRun {
		if err := seeder.SeedCoreTenantModulesForProfile(ctx, systemrepo.NewRepository(db)); err != nil {
			return fmt.Errorf("seed core tenant modules: %w", err)
		}
		if postOnly {
			if err := seeder.SeedUsers(ctx, seedDataDir); err != nil {
				return fmt.Errorf("users seed after unified seed: %w", err)
			}
		}
		if err := seeder.LinkEmployeeUsers(ctx); err != nil {
			return fmt.Errorf("link employees to users: %w", err)
		}
		if err := seeder.SeedUserRoles(ctx, seedDataDir); err != nil {
			return fmt.Errorf("user_roles seed: %w", err)
		}
		if err := seed.EnsurePlatformOperator(ctx, db); err != nil {
			return fmt.Errorf("platform operator: %w", err)
		}
		appVersion := buildinfo.Get().Version
		if err := seed.RecordSeedMetadata(ctx, db, profile, profile, userCount, moduleCount, checksum, appVersion); err != nil {
			return fmt.Errorf("record seed metadata: %w", err)
		}
		// Last: a shared bundle counts as imported only once every step above succeeded.
		if !postOnly {
			if err := seeder.RecordSharedTenantImports(ctx, appVersion); err != nil {
				return err
			}
		}
		seed.PrintLoginInstructions(seedDataDir)
	} else {
		dctx := logging.WithOperation(ctx, "cmd", "seed")
		logging.InfraEvent(dctx, slog.LevelInfo, "cmd.seed.dryrun_done")
	}
	return nil
}

// runPgDump creates a pg_dump backup to a timestamped file.
// Output dir: SEED_BACKUP_DIR env or current directory. PG_DUMP overrides the binary path.
// db is the already-open pool (used to detect pg_dump version without a second dial).
func runPgDump(ctx context.Context, databaseURL string, db *pgxpool.Pool) error {
	outDir := os.Getenv("SEED_BACKUP_DIR")
	if outDir == "" {
		if wd, err := os.Getwd(); err == nil {
			// Prefer repo backup dir when run from backend/ (local dev).
			candidate := filepath.Join(wd, "..", "infra", "data", "backups", "postgres")
			if st, err := os.Stat(filepath.Dir(candidate)); err == nil && st.IsDir() {
				outDir = candidate
			} else {
				outDir = "."
			}
		} else {
			outDir = "."
		}
	}
	outDir = filepath.Clean(outDir)
	//nolint:gosec // G703: CLI seed tool output directory.
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}
	ts := time.Now().Format("2006-01-02T15-04-05")
	outPath := filepath.Join(outDir, fmt.Sprintf("seed-backup-%s.sql", ts))
	pgDump, err := resolvePgDumpBinary(ctx, databaseURL, db)
	if err != nil {
		return err
	}
	// The password goes to pg_dump in its environment, never on the command
	// line, where every process on the host could read it during the dump.
	connArg, connEnv, err := platformdb.LibpqTarget(databaseURL)
	if err != nil {
		return fmt.Errorf("pg_dump target: %w", err)
	}
	// Tables are under FORCE ROW LEVEL SECURITY. The owner bypasses it
	// (superuser or BYPASSRLS); with row security off a role that does not
	// fails the dump instead of writing a silently partial one.
	if err := seed.RequireRLSBypassRole(ctx, db); err != nil {
		return fmt.Errorf("pg_dump: %w", err)
	}
	args := []string{"-Fp", "-f", outPath}
	if connArg != "" {
		args = append([]string{"--dbname=" + connArg}, args...)
	}
	// #nosec G204 G702 -- pgDump path is resolved locally; the target/outPath are args, not shell-expanded.
	cmd := exec.CommandContext(ctx, pgDump, args...)
	cmd.Env = append(os.Environ(), connEnv...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pg_dump: %w", err)
	}
	bctx := logging.RootContext("cmd", "seed")
	logging.InfraEvent(
		bctx, slog.LevelInfo, "cmd.seed.backup_created",
		slog.String("path", outPath),
		slog.String("pg_dump", pgDump),
	)
	return nil
}

func resolvePgDumpBinary(ctx context.Context, databaseURL string, db *pgxpool.Pool) (string, error) {
	if p := strings.TrimSpace(os.Getenv("PG_DUMP")); p != "" {
		return p, nil
	}
	serverMajor, serverErr := postgresServerMajor(ctx, db)
	if serverErr == nil && serverMajor > 0 {
		for _, candidate := range versionMatchedPgDumpCandidates(serverMajor) {
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				return candidate, nil
			}
		}
	}
	if p, err := exec.LookPath("pg_dump"); err == nil {
		if serverErr == nil && serverMajor > 0 {
			if clientMajor, cerr := pgDumpClientMajor(p); cerr == nil && clientMajor < serverMajor {
				return "", fmt.Errorf(
					"pg_dump major %d is older than server major %d; install a matching client "+
						"(e.g. brew install postgresql@%d) or set PG_DUMP to that binary",
					clientMajor, serverMajor, serverMajor,
				)
			}
		}
		return p, nil
	}
	if serverErr == nil && serverMajor > 0 {
		return "", fmt.Errorf(
			"pg_dump not found; install a PostgreSQL %d client (e.g. brew install postgresql@%d) or set PG_DUMP",
			serverMajor, serverMajor,
		)
	}
	return "pg_dump", nil
}

func versionMatchedPgDumpCandidates(major int) []string {
	names := []string{
		filepath.Join("/opt/homebrew/opt", fmt.Sprintf("postgresql@%d", major), "bin", "pg_dump"),
		filepath.Join("/usr/local/opt", fmt.Sprintf("postgresql@%d", major), "bin", "pg_dump"),
		filepath.Join("/opt/homebrew/opt", "libpq", "bin", "pg_dump"),
		filepath.Join("/usr/local/opt", "libpq", "bin", "pg_dump"),
	}
	return names
}

func pgDumpClientMajor(pgDump string) (int, error) {
	// #nosec G204 -- pgDump is a local binary path from LookPath/Stat.
	out, err := exec.CommandContext(context.Background(), pgDump, "--version").Output()
	if err != nil {
		return 0, err
	}
	// eg. "pg_dump (PostgreSQL) 16.13 (Homebrew)"
	fields := strings.Fields(string(out))
	for i, f := range fields {
		if strings.HasPrefix(f, "PostgreSQL") && i+1 < len(fields) {
			majorStr, _, _ := strings.Cut(fields[i+1], ".")
			return strconv.Atoi(majorStr)
		}
		if i > 0 && fields[i-1] == "(PostgreSQL)" {
			majorStr, _, _ := strings.Cut(f, ".")
			if n, err := strconv.Atoi(majorStr); err == nil {
				return n, nil
			}
		}
	}
	for _, f := range fields {
		if len(f) > 0 && f[0] >= '0' && f[0] <= '9' {
			majorStr, _, _ := strings.Cut(f, ".")
			if n, err := strconv.Atoi(majorStr); err == nil {
				return n, nil
			}
		}
	}
	return 0, fmt.Errorf("parse pg_dump --version: %q", strings.TrimSpace(string(out)))
}

// postgresServerMajor returns the major version of the running PostgreSQL server
// using the already-open pool — avoids opening a second connection just for version detection.
func postgresServerMajor(ctx context.Context, db *pgxpool.Pool) (int, error) {
	var version string
	if err := db.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
		return 0, err
	}
	majorStr, _, _ := strings.Cut(strings.TrimSpace(version), ".")
	major, err := strconv.Atoi(majorStr)
	if err != nil {
		return 0, fmt.Errorf("parse server version %q: %w", version, err)
	}
	return major, nil
}

// validate checks the seed files of one profile (validate) or every profile
// (validate-all) without touching a database, so it needs no configuration.
func validate() error {
	logging.Configure(logging.Config{Level: "info", Service: "seed", Env: string(config.ProcessEnv())})
	profile := seed.ResolveProfile()
	seedDataDir := strings.TrimSpace(os.Getenv("SEED_DATA_DIR"))
	if seedDataDir == "" {
		detected, err := seed.AutoDetectSeedDataDir(profile)
		if err != nil {
			return fmt.Errorf("validate: %w", err)
		}
		seedDataDir = detected
	}
	profiles := []string{profile}
	if cli.HasArg("validate-all") || cli.HasArg("--validate-all") {
		found, err := seed.ListProfiles(seedDataDir)
		if err != nil {
			return fmt.Errorf("validate-all: %w", err)
		}
		if len(found) == 0 {
			return fmt.Errorf("validate-all: no seed profiles under %s", seedDataDir)
		}
		profiles = found
	}
	for _, p := range profiles {
		if err := seed.ValidateSeedFiles(seedDataDir, p); err != nil {
			return fmt.Errorf("validate %s: %w", p, err)
		}
		logging.InfraEvent(logging.RootContext("cmd", "seed"), slog.LevelInfo, "cmd.seed.validate_done",
			slog.String("profile", p))
	}
	return nil
}
