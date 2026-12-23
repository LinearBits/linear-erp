package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type orderStockCalls struct {
	calls []string
	held  float64
}

func (o *orderStockCalls) HoldSalesOrderStock(_ context.Context, order map[string]any, _ string) error {
	o.calls = append(o.calls, "hold "+conv.AsString(order["id"]))
	return nil
}

func (o *orderStockCalls) HoldAvailableSalesOrderStock(_ context.Context, order map[string]any, _ string) error {
	o.calls = append(o.calls, "hold available "+conv.AsString(order["id"]))
	return nil
}

func (o *orderStockCalls) SalesOrderStock(context.Context, map[string]any, string) ([]plugincaps.SalesOrderLineStock, error) {
	return []plugincaps.SalesOrderLineStock{{Stocked: true, ToShip: 5, Held: o.held}}, nil
}

func (o *orderStockCalls) ShipSalesDelivery(_ context.Context, delivery, _ map[string]any) error {
	o.calls = append(o.calls, "ship "+conv.AsString(delivery["id"]))
	return nil
}

func (o *orderStockCalls) ReturnSalesDelivery(_ context.Context, delivery map[string]any) error {
	o.calls = append(o.calls, "return "+conv.AsString(delivery["id"]))
	return nil
}

func (o *orderStockCalls) LockSalesOrderStock(context.Context, map[string]any, string, string) error {
	return nil
}

func (o *orderStockCalls) KeepSetAsideBundles(context.Context, map[string]any) error {
	return nil
}

func (o *orderStockCalls) SalesDeliveryParts(context.Context, map[string]any) ([]plugincaps.SalesDeliveryPart, error) {
	return nil, nil
}

func (o *orderStockCalls) TrimSalesOrderStock(_ context.Context, order map[string]any) error {
	o.calls = append(o.calls, "trim "+conv.AsString(order["id"]))
	return nil
}

func (o *orderStockCalls) ReleaseSalesOrderStock(_ context.Context, orderID string) error {
	o.calls = append(o.calls, "release "+orderID)
	return nil
}

// Confirming an order holds its stock; routing it to approval does not;
// cancelling a confirmed one frees it.
func TestSalesOrderStatusMovesItsStock(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "credit_limit": 1000.0, "account_balance": 800.0})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Bolt", "min_price": 90.0})
	for id, price := range map[string]float64{"so-1": 100, "so-2": 80} {
		order := approvalOrder(price)
		order["id"], order["status"] = id, salesOrderPending
		repo.Seed("SalesOrder", order)
	}
	port := crud.NewCRUDPort(repo)
	registry := salesTestRegistry(port)
	stock := &orderStockCalls{}
	registry.Register(plugincaps.CapSalesOrderStock, plugincaps.SalesOrderStockPort(stock))
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: port, Registry: registry, EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}), newMockSaleStore(repo))
	ctx := testutil.ScopedContext(t, "t1", "c1", "u-sup", "supervisor")

	if _, err := svc.salesOrders.Update(ctx, "so-1", map[string]any{"status": salesOrderConfirmed}); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	// Below the minimum price: waits for approval, holds nothing yet.
	if _, err := svc.salesOrders.Update(ctx, "so-2", map[string]any{"status": salesOrderConfirmed}); err != nil {
		t.Fatalf("confirm below minimum: %v", err)
	}
	if _, err := svc.salesOrders.Update(ctx, "so-1", map[string]any{"status": salesOrderProcessing}); err != nil {
		t.Fatalf("processing: %v", err)
	}
	if _, err := svc.salesOrders.Update(ctx, "so-1", map[string]any{"status": salesOrderCancelled}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if want := []string{"hold so-1", "release so-1"}; !reflect.DeepEqual(stock.calls, want) {
		t.Fatalf("stock calls = %v, want %v", stock.calls, want)
	}
}
