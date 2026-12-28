package testutil

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/migrate"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

// MigrateDatabase applies the linear-pad migration tree (backend/db/migrations:
// Pad's migrations, the ERP baseline and every later one) to pool with the
// engine the Pad API and cmd/migrate use. Migration 335 needs the platform
// owner's address, so PLATFORM_ADMIN_EMAIL defaults to owner@linearbits.com.
func MigrateDatabase(tb testing.TB, ctx context.Context, pool *pgxpool.Pool) error {
	tb.Helper()
	if strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_EMAIL")) == "" {
		tb.Setenv("PLATFORM_ADMIN_EMAIL", "owner@linearbits.com")
	}
	dir := schemasql.MigrationsDir()
	if os.Getenv("MIGRATIONS_DIR") == "" {
		_, source, _, _ := runtime.Caller(0)
		host := filepath.Join(filepath.Dir(source), "../../../../linear-bits/backend/db/migrations")
		if _, err := os.Stat(filepath.Join(host, "identity/001_identity_schema.sql")); err == nil {
			dir = host
		}
	}
	return migrate.Tree(config.ComposeMigrationTree(dir)).Migrate(ctx, pool, migrate.Approval{})
}
