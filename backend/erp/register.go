package erp

import (
	"context"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// Compile-time check that *Runtime satisfies the open-source host contract.
var _ erpcontract.Runtime = (*Runtime)(nil)

func init() {
	erpcontract.RegisterProvider(func(ctx context.Context, opts erpcontract.Options) (erpcontract.Runtime, error) {
		return Open(ctx, opts)
	})
	erpcontract.RegisterPrivacyPlan(PrivacyPlan())
	erpcontract.RegisterTenantDirectory(tenantDirectory{})
}
