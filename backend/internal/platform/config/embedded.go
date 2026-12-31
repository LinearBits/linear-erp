package config

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/LinearBits/linear-bits/shared/migrate"
	"github.com/LinearBits/linear-bits/shared/migrate/basebootstrap"
	"github.com/caarlos0/env/v11"

	migrations "github.com/LinearBits/linear-erp/db/migrations"
)

// EmbeddedOptions supplies overrides from the host Linear Pad process when the
// ERP backend runs in-process inside linear-bits/backend.
type EmbeddedOptions struct {
	AppEnv           string
	HTTPPort         string
	DatabaseURL      string
	OwnerDatabaseURL string
	// Migrations is the host's embedded migration tree (Linear Pad's
	// backend/db/migrations).
	Migrations     fs.FS
	AllowedOrigins []string
	APIDocsEnabled bool
	// AppURL is the host app's public address (LinearBits' APP_URL). When set,
	// ERP is served under <AppURL>/erp on that one origin, and every link ERP
	// mails out (invitations, notifications, welcome mail) opens there rather
	// than on a per-workspace subdomain.
	AppURL string
}

// LoadEmbedded builds and validates an ERP Config for in-process hosting inside
// Linear Pad. Unlike standalone [Load], it does not crawl sibling checkouts for
// `.secrets.yaml` unless SECRETS_YAML_PATH is explicitly set, merges Linear
// Pad's database/origin settings, and fails closed: APP_ENV and
// APP_ENCRYPTION_KEY are required in every environment.
func LoadEmbedded(opts EmbeddedOptions) (Config, error) {
	if strings.TrimSpace(os.Getenv("SECRETS_YAML_PATH")) != "" {
		loadSecretsYAML()
	}

	var raw configRaw
	if err := env.Parse(&raw); err != nil {
		return Config{}, fmt.Errorf("erp env parse: %w", err)
	}

	cfg := raw.asConfig()
	cfg.EmbeddedMode = true
	// Bound embedded ERP pool sizes when unset so multi-replica Pad + ERP
	// share Postgres max_connections safely without pinning idle connections.
	if strings.TrimSpace(os.Getenv("DB_MAX_CONNS")) == "" && cfg.DBMaxConns > 12 {
		cfg.DBMaxConns = 12
		if cfg.DBMinConns > cfg.DBMaxConns {
			cfg.DBMinConns = cfg.DBMaxConns
		}
	}
	if strings.TrimSpace(os.Getenv("DB_MIN_CONNS")) == "" && cfg.DBMinConns > 0 {
		cfg.DBMinConns = 0
	}
	if strings.TrimSpace(os.Getenv("DATABASE_JOBS_MAX_CONNS")) == "" && cfg.DatabaseJobsMaxConns > 4 {
		cfg.DatabaseJobsMaxConns = 4
	}

	// Resolve environment: the host's value wins, then APP_ENV. There is no
	// default: guessing development would switch off every production guard
	// (required keys, TLS to the database, the RLS bypass role) for a process
	// that is merely missing its configuration.
	if envName := strings.TrimSpace(opts.AppEnv); envName != "" {
		cfg.AppEnv = Env(strings.ToLower(envName))
	} else if strings.TrimSpace(string(cfg.AppEnv)) == "" {
		return Config{}, fmt.Errorf("APP_ENV is required for the embedded ERP (development, test, staging or production)")
	}

	if port := strings.TrimSpace(opts.HTTPPort); port != "" {
		cfg.HTTPPort = port
	} else if strings.TrimSpace(cfg.HTTPPort) == "" {
		cfg.HTTPPort = "8070"
	}

	if dsn := strings.TrimSpace(opts.DatabaseURL); dsn != "" {
		cfg.DatabaseURL = dsn
	} else {
		resolvedDB, err := resolveDatabaseURLFromEnv(cfg.DatabaseURL)
		if err != nil {
			return Config{}, err
		}
		cfg.DatabaseURL = resolvedDB
	}
	cfg.DatabaseURL = cfg.applyDBSSL()

	if owner := strings.TrimSpace(opts.OwnerDatabaseURL); owner != "" {
		cfg.OwnerDatabaseURL = owner
	}
	if opts.Migrations != nil {
		cfg.Migrations = opts.Migrations
	}
	if opts.APIDocsEnabled {
		cfg.APIDocsEnabled = true
	}
	if base := EmbeddedAppBaseURL(opts.AppURL); base != "" {
		cfg.AppBaseURL = base
		if strings.TrimSpace(os.Getenv("APP_BASE_DOMAIN")) == "" {
			if parsed, err := url.Parse(strings.TrimSpace(opts.AppURL)); err == nil && parsed.Hostname() != "" {
				cfg.AppBaseDomain = strings.ToLower(parsed.Hostname())
				cfg.CORSOrigins = maybeAppendTenantWildcardCORS(cfg.CORSOrigins, cfg.AppBaseDomain)
			}
		}
	}
	if cfg.MaxOwnedWorkspaces <= 0 {
		cfg.MaxOwnedWorkspaces = 5
	}

	// Merge Linear Pad allowed origins into ERP CORS origins so Learn and ERP
	// frontends share the unified backend without CORS/CSRF friction.
	if len(opts.AllowedOrigins) > 0 {
		seen := make(map[string]struct{}, len(cfg.CORSOrigins)+len(opts.AllowedOrigins))
		merged := make([]string, 0, len(cfg.CORSOrigins)+len(opts.AllowedOrigins))
		for _, origin := range append(cfg.CORSOrigins, opts.AllowedOrigins...) {
			trimmed := strings.TrimRight(strings.TrimSpace(origin), "/")
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			merged = append(merged, trimmed)
		}
		cfg.CORSOrigins = merged
	}

	// Encryption key: every environment provides APP_ENCRYPTION_KEY. A key
	// derived from the database URL would be recoverable by anyone who knows
	// the URL, and would silently change (orphaning every sealed secret) when
	// the URL does.
	if strings.TrimSpace(raw.EncryptionKey) == "" {
		return Config{}, fmt.Errorf("APP_ENCRYPTION_KEY is required in %s (generate with: openssl rand -hex 32)", cfg.AppEnv)
	}
	if err := cfg.setEncryptionKeys(&raw); err != nil {
		return Config{}, err
	}

	// In unified mode Redis remains optional unless REDIS_REQUIRED=true is
	// explicitly set in the environment (Redis is still used automatically when
	// REDIS_URL is configured). Clear config_raw.go's localhost envDefault when
	// REDIS_URL is omitted so embedded production doesn't fail or dial localhost.
	if strings.TrimSpace(os.Getenv("REDIS_REQUIRED")) == "" {
		cfg.RedisRequired = false
	}
	if strings.TrimSpace(os.Getenv("REDIS_URL")) == "" && !cfg.RedisRequired {
		cfg.RedisURL = ""
	}

	if cfg.DebugLogBodies && !cfg.AppEnv.IsProductionLike() && os.Getenv("DEBUG_LOG_BODIES_CONFIRM") != "1" {
		cfg.DebugLogBodies = false
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	applyDevelopmentDefaultRateLimits(&cfg)
	return cfg, nil
}

// EmbeddedAppBaseURL is the address ERP serves at inside the host app whose
// public address is appURL: its /erp mount. It is "" without an app address.
func EmbeddedAppBaseURL(appURL string) string {
	base := strings.TrimRight(strings.TrimSpace(appURL), "/")
	if base == "" {
		return ""
	}
	return base + "/erp"
}

// WebOrigin is the site people open this installation at, for links in mail to
// people outside it; the pages of the ERP start with /erp there. AppBaseURL
// already ends in /erp inside the host app. It is "" without an app address.
func (c Config) WebOrigin() string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(c.AppBaseURL), "/"), "/erp")
}

// FindMigrationsDir returns explicit when it is set, else the first
// backend/db/migrations path reachable from the working directory (the
// repository root, backend/ or backend/erp) that holds the ERP baseline, else "".
func FindMigrationsDir(explicit string) string {
	if dir := strings.TrimSpace(explicit); dir != "" {
		return dir
	}
	for _, candidate := range []string{
		filepath.Join("backend", "db", "migrations"),
		filepath.Join("db", "migrations"),
		filepath.Join("..", "db", "migrations"),
		filepath.Join("..", "..", "db", "migrations"),
		filepath.Join("..", "..", "..", "db", "migrations"),
		filepath.Join("..", "..", "linear-bits", "backend", "db", "migrations"),
		filepath.Join("..", "linear-bits", "backend", "db", "migrations"),
		filepath.Join("..", "..", "..", "linear-bits", "backend", "db", "migrations"),
	} {
		if info, err := os.Stat(filepath.Join(candidate, migrate.ERPBaselineVersion+".sql")); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// ComposeMigrationTreeE validates dir when non-empty and returns a unified
// fs.FS containing both base bootstrap migrations and co-located ERP
// migrations. Nonexistent or non-directory explicit paths fail loudly.
func ComposeMigrationTreeE(dir string) (fs.FS, error) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{Module: "erp", FS: migrations.FS()}), nil
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return nil, fmt.Errorf("MIGRATIONS_DIR %q: %w", trimmed, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("MIGRATIONS_DIR %q is not a directory", trimmed)
	}
	return ComposeMigrationTree(trimmed), nil
}

// ComposeMigrationTree returns a unified fs.FS containing both base bootstrap
// migrations and co-located ERP migrations regardless of whether dir holds
// both, only base, only erp, or is empty.
func ComposeMigrationTree(dir string) fs.FS {
	if strings.TrimSpace(dir) == "" {
		return migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{Module: "erp", FS: migrations.FS()})
	}
	diskFS := os.DirFS(dir)
	_, baseErr := fs.Stat(diskFS, "base/001_extensions_and_ledger.sql")
	_, erpErr := fs.Stat(diskFS, migrate.ERPBaselineVersion+".sql")
	hasBase := baseErr == nil
	hasERP := erpErr == nil
	switch {
	case hasBase && hasERP:
		return diskFS
	case hasBase && !hasERP:
		return migrate.ComposeFS(diskFS, migrate.ModuleFS{Module: "erp", FS: migrations.FS()})
	case !hasBase && hasERP:
		return migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{FS: diskFS})
	default:
		return migrate.ComposeFS(basebootstrap.FS(), migrate.ModuleFS{FS: diskFS}, migrate.ModuleFS{Module: "erp", FS: migrations.FS()})
	}
}

// MigrationTree is the migration tree the host embedded, else the composed
// directory FindMigrationsDir finds (falling back to embedded base+erp).
func (c Config) MigrationTree() fs.FS {
	if c.Migrations != nil {
		return c.Migrations
	}
	return ComposeMigrationTree(FindMigrationsDir(c.MigrationsDir))
}

// LoadMigrationConfig parses only the database, environment, and logging
// settings needed by migration CLIs (such as cmd/migrate), without requiring
// HTTP runtime secrets like JWT_SECRET or APP_ENCRYPTION_KEY.
func LoadMigrationConfig() (Config, error) {
	if strings.TrimSpace(os.Getenv("SECRETS_YAML_PATH")) != "" {
		loadSecretsYAML()
	}

	var raw configRaw
	if err := env.Parse(&raw); err != nil {
		return Config{}, fmt.Errorf("erp migrate env parse: %w", err)
	}
	cfg := raw.asConfig()
	cfg.EmbeddedMode = true
	if strings.TrimSpace(string(cfg.AppEnv)) == "" {
		cfg.AppEnv = EnvDevelopment
	}
	resolvedDB, err := resolveDatabaseURLFromEnv(cfg.DatabaseURL)
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseURL = resolvedDB
	cfg.DatabaseURL = cfg.applyDBSSL()
	if strings.TrimSpace(cfg.OwnerDSN()) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL or OWNER_DATABASE_URL is required")
	}
	return cfg, nil
}
