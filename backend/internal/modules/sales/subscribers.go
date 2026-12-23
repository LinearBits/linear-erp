package sales

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// backorderToppers sets free stock aside for the orders waiting for it.
type backorderToppers interface {
	TopUpBackorders(ctx context.Context, companyID, productID string) error
}

// RegisterSubscribers sets stock aside for sales orders that wait for it, when
// it arrives and when a cancelled order frees it. An order holds at most what
// it has left to ship, so a redelivered event sets nothing aside twice. Stock
// that arrives while sales is off is set aside too: nothing asks again when it
// is switched on.
func (m *SalesModule) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	for _, event := range []events.Type{events.StockUpdated, events.SalesOrderCancelled} {
		bus.Subscribe(event, "sales.backorders", m.onStockFreed)
	}
}

func (m *SalesModule) onStockFreed(ctx context.Context, ev events.Event) error {
	svc, ok := m.svc.(backorderToppers)
	if !ok {
		return nil
	}
	productID := ""
	if ev.Type == events.StockUpdated {
		if productID = conv.AsString(ev.Payload["product_id"]); productID == "" || conv.ToFloat64(ev.Payload["quantity_change"]) <= 0 {
			return nil
		}
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = ev.TenantID, ev.CompanyID
	return svc.TopUpBackorders(tenant.WithScope(ctx, scope), ev.CompanyID, productID)
}
