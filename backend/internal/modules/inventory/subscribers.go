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
// finance would have run it. A company with inventory off keeps no stock, so
// the gate skips a new invoice, but not what undoes goods that did leave stock:
// a skipped event never comes back. Invoice stock skips lines already moved, so
// a redelivery moves nothing twice.
func (m *InventoryModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	gated := events.WithSubscriberPluginGate("inventory", m.pluginEnabled, m.onInvoiceStockRequested)
	bus.Subscribe(stockpost.EventInvoiceStockRequested, "inventory.invoice_stock", func(ctx context.Context, ev events.Event) error {
		undoes, err := m.undoesMovedStock(ctx, ev)
		if err != nil {
			return err
		}
		if undoes {
			return m.onInvoiceStockRequested(ctx, ev)
		}
		return gated(ctx, ev)
	})
}

// undoesMovedStock reports a request that only takes back what is on record:
// a void of an invoice or credit note, or goods coming back that left stock.
func (m *InventoryModule) undoesMovedStock(ctx context.Context, ev events.Event) (bool, error) {
	req, err := stockpost.DecodeInvoiceStock(ev)
	if err != nil {
		return false, err
	}
	switch req.Op {
	case stockpost.OpRestockVoidedInvoice, stockpost.OpUnstockVoidedCreditNote:
		return true, nil
	case stockpost.OpRestockCreditNote:
		shipped, ok := m.svc.(interface {
			CreditsShippedGoods(ctx context.Context, note map[string]any) (bool, error)
		})
		if !ok {
			return false, nil
		}
		return shipped.CreditsShippedGoods(eventScope(ctx, ev), req.Document)
	}
	return false, nil
}

// eventScope keeps the outbox dispatcher's scope (its role lets a system
// delivery through permission checks; RLS stays confined to the event's
// tenant), only pinned to the event's tenant and company.
func eventScope(ctx context.Context, ev events.Event) context.Context {
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	return tenant.WithScope(ctx, scope)
}

func (m *InventoryModule) onInvoiceStockRequested(ctx context.Context, ev events.Event) error {
	ctx = eventScope(ctx, ev)
	port := plugincaps.InvoiceStockPort(m.svc)
	if m.txMgr == nil {
		return stockpost.ApplyInvoiceStock(ctx, port, ev)
	}
	return m.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return stockpost.ApplyInvoiceStock(txCtx, port, ev)
	})
}
