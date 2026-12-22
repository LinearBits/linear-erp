package hr

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers gives a newly provisioned company its first leave types.
func (m *HRModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil || m.crud == nil {
		return
	}
	bus.Subscribe(events.CompanyProvisioned, "hr.default_leave_types", m.onCompanyProvisioned)
}

func (m *HRModule) onCompanyProvisioned(ctx context.Context, event events.Event) error {
	if event.TenantID == "" || event.CompanyID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: event.CompanyID})
	return service.SeedDefaultLeaveTypes(ctx, m.crud, event.TenantID, event.CompanyID)
}
