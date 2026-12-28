package erp

import (
	"github.com/LinearBits/linear-bits/shared/erpcontract"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// MigrationsLedger is the one migration ledger: the ERP's schema history is
// part of the linear-pad tree (backend/db/migrations) the Pad API applies.
const MigrationsLedger = erpcontract.MigrationsLedger

// ResolveMigrationsDir returns explicit when set, else the backend/db/migrations
// directory reachable from the working directory that holds the ERP baseline, else "".
func ResolveMigrationsDir(explicit string) string {
	return config.FindMigrationsDir(explicit)
}
