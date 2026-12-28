package testutil

import (
	"context"
	"os"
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
	return migrate.Tree(config.ComposeMigrationTree(schemasql.MigrationsDir())).Migrate(ctx, pool, migrate.Approval{})
}
