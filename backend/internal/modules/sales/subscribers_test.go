package sales

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type toppedUp struct {
	service.Service
	calls []string
}

func (s *toppedUp) TopUpBackorders(ctx context.Context, companyID, productID string) error {
	s.calls = append(s.calls, tenant.FromContext(ctx).TenantID+"/"+companyID+"/"+productID)
	return nil
}

// Stock that arrives goes to the orders waiting for that product, a cancelled
// order's to all of them; stock that leaves changes nothing.
func TestFreedStockTopsUpWaitingOrders(t *testing.T) {
	svc := &toppedUp{}
	bus := events.NewBus()
	NewModule(svc, depstest.Complete(pluginkit.ServiceDeps{})).RegisterSubscribers(bus)
	for _, ev := range []events.Event{
		{Type: events.StockUpdated, Payload: map[string]any{"product_id": "p1", "quantity_change": 5.0}},
		{Type: events.StockUpdated, Payload: map[string]any{"product_id": "p1", "quantity_change": -5.0}},
		{Type: events.StockUpdated, Payload: map[string]any{"quantity_change": 5.0}},
		{Type: events.SalesOrderCancelled, Payload: map[string]any{"entity_id": "so-1"}},
	} {
		ev.TenantID, ev.CompanyID = "t1", "c1"
		bus.Publish(context.Background(), ev)
	}
	if want := []string{"t1/c1/p1", "t1/c1/"}; !reflect.DeepEqual(svc.calls, want) {
		t.Fatalf("topped up %v, want %v", svc.calls, want)
	}
}
