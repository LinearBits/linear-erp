package erp

import (
	"context"
	"time"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Compile-time check that *Runtime satisfies erpcontract.SaaSRevenueReader.
var _ erpcontract.SaaSRevenueReader = (*Runtime)(nil)

// ListSaaSRevenueEntries delegates to the billing module repository so ERP's
// facade never queries suite-owned tables directly.
func (r *Runtime) ListSaaSRevenueEntries(ctx context.Context, since time.Time, searchQuery string) ([]erpcontract.UnifiedRevenueEntry, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []erpcontract.UnifiedRevenueEntry{}, nil
	}
	return billingrepo.NewRepository(r.app.DBPool()).ListSaaSRevenueEntries(tenant.BypassContext(ctx), since, searchQuery)
}
