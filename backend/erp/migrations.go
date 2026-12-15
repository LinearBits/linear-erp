package erp

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteschema"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// MigrationsLedger is the one migration ledger: the ERP's schema history is
// part of the linear-pad tree (backend/db/migrations) the Pad API applies.
const MigrationsLedger = erpcontract.MigrationsLedger

// ResolveMigrationsDir returns explicit when set, else the backend/db/migrations
// directory reachable from the working directory that holds the ERP baseline, else "".
func ResolveMigrationsDir(explicit string) string {
	return config.FindMigrationsDir(explicit)
}

// ReconcileSuiteSchemas brings the ERP suite layout (ERP_SUITE_SCHEMAS,
// ERP_DECOUPLE_SUITE_FKS) in line on the database at dsn. It runs after each
// migration run of the linear-pad tree, as the database owner.
func ReconcileSuiteSchemas(ctx context.Context, dsn string) error {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return fmt.Errorf("erp suite schemas: database URL is empty")
	}
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("erp suite schemas: parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("erp suite schemas: connect: %w", err)
	}
	defer pool.Close()
	if _, err := suiteschema.Apply(ctx, pool, pluginkit.All(), nil); err != nil {
		return fmt.Errorf("erp suite schemas: %w", err)
	}
	return nil
}
