package inventory

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers applies the invoice stock finance deferred on the outbox
// while inventory was unreachable (stockpost), in a transaction of its own as
// finance would have run it. A tenant with inventory off keeps no stock, so
// the gate skips its events. Invoice stock skips lines already moved, so a
// redelivery moves nothing twice.
func (m *InventoryModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	bus.Subscribe(stockpost.EventInvoiceStockRequested, "inventory.invoice_stock",
		events.WithSubscriberPluginGate("inventory", m.pluginEnabled, m.onInvoiceStockRequested))
}

func (m *InventoryModule) onInvoiceStockRequested(ctx context.Context, ev events.Event) error {
	// Keep the outbox dispatcher's scope (its role lets a system delivery
	// through permission checks; RLS stays confined to the event's tenant),
	// only pinned to the event's tenant and company.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	ctx = tenant.WithScope(ctx, scope)
	port := plugincaps.InvoiceStockPort(m.svc)
	if m.txMgr == nil {
		return stockpost.ApplyInvoiceStock(ctx, port, ev)
	}
	return m.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return stockpost.ApplyInvoiceStock(txCtx, port, ev)
	})
}
