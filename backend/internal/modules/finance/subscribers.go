package finance

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers loads the standard chart of accounts into every newly
// provisioned company, so its tills and sales post from the first day. The
// load is idempotent, so an outbox redelivery adds nothing twice.
//
// It also takes the journal requests other suites deferred to the outbox. Those
// are not gated on finance being on: a request that arrives while finance is
// off is kept and posted once it is on.
func (m *FinanceModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	bus.Subscribe(events.CompanyProvisioned, "finance.standard_chart", m.onCompanyProvisioned)
	ledger := m.journalRequests()
	bus.Subscribe(journalpost.EventPostRequested, "finance.journal_requests", ledger.handleOutboxEvent)
	bus.Subscribe(journalpost.EventReverseRequested, "finance.journal_reversals", ledger.handleOutboxEvent)
}

func (m *FinanceModule) onCompanyProvisioned(ctx context.Context, event events.Event) error {
	if event.TenantID == "" || event.CompanyID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: event.CompanyID})
	return m.CreateDefaultChart(ctx, plugincaps.CompanyDefaults{TenantID: event.TenantID, CompanyID: event.CompanyID})
}

func (m *FinanceModule) CreateDefaultChart(ctx context.Context, company plugincaps.CompanyDefaults) error {
	_, err := m.svc.LoadStandardChart(ctx, company.TenantID, company.CompanyID)
	return err
}
