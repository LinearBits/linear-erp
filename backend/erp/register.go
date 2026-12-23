package erp

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/suiteschema"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Compile-time check that *Runtime satisfies the open-source host contract.
var _ erpcontract.Runtime = (*Runtime)(nil)

func init() {
	erpcontract.RegisterProvider(func(ctx context.Context, opts erpcontract.Options) (erpcontract.Runtime, error) {
		return Open(ctx, opts)
	})
	erpcontract.RegisterPostMigrate(func(ctx context.Context, pool *pgxpool.Pool) error {
		_, err := suiteschema.Apply(ctx, pool, pluginkit.All(), nil)
		return err
	})
	erpcontract.RegisterPrivacyPlan(PrivacyPlan())
	erpcontract.RegisterTenantDirectory(tenantDirectory{})
}
