package erp

import (
	"context"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/LinearBits/linear-bits/shared/migrate"

	"github.com/LinearBits/linear-erp/db/migrations"
)

// Compile-time check that *Runtime satisfies the open-source host contract.
var _ erpcontract.Runtime = (*Runtime)(nil)

func init() {
	migrate.RegisterModuleFS("erp", migrations.FS())
	erpcontract.RegisterProvider(func(ctx context.Context, opts erpcontract.Options) (erpcontract.Runtime, error) {
		return Open(ctx, opts)
	})
	erpcontract.RegisterPrivacyPlan(PrivacyPlan())
	erpcontract.RegisterTenantDirectory(tenantDirectory{})
}
