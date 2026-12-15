package pos

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers applies the drawer movements another suite deferred on
// the outbox while POS was unreachable (stockpost: a voided settlement's cash
// refund). A tenant with POS off has no drawer, so the gate skips its events;
// each movement carries its idempotency key, so a redelivery moves no cash
// twice.
func (m *POSModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	bus.Subscribe(stockpost.EventRegisterCashRequested, "pos.register_cash",
		events.WithSubscriberPluginGate("pos", m.deps.PluginEnabled, m.onRegisterCashRequested))
}

func (m *POSModule) onRegisterCashRequested(ctx context.Context, ev events.Event) error {
	// Keep the outbox dispatcher's scope (its role lets a system delivery
	// through permission checks; RLS stays confined to the event's tenant),
	// only pinned to the event's tenant and company.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	ctx = tenant.WithScope(ctx, scope)
	port := NewSessionOpsPort(m.svc)
	if m.deps.TxMgr == nil {
		return stockpost.ApplyRegisterCash(ctx, port, ev)
	}
	return m.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return stockpost.ApplyRegisterCash(txCtx, port, ev)
	})
}
