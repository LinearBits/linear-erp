package erp

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/config"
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

// ReconcileSuiteSchemas is retained as a compatibility no-op: all ERP tables
// now reside directly in the unified `erp` schema.
func ReconcileSuiteSchemas(_ context.Context, _ string) error {
	return nil
}
