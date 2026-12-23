//go:build integration

package http_test

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// deadlocks is how often a transaction of this process was run again because
// the database broke a deadlock with it.
func deadlocks(t *testing.T) (count float64) {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() != "linearbits_repo_tx_retries_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "code" && label.GetValue() == "40P01" {
					count += metric.GetCounter().GetValue()
				}
			}
		}
	}
	return count
}

// Several people confirm, deliver, invoice, void and cancel orders of the same
// goods for one customer, listed in another order on each, while somebody else
// moves those goods between the warehouses. No transaction waits in a circle
// with another, and the goods are all back at the end.
//
// Each commit still turns away whoever waited for the same rows, so a call can
// use up its tries while nobody pauses. It has changed nothing then, and the
// person presses again.
func TestPeopleOnOrdersOfTheSameGoodsDoNotDeadlock(t *testing.T) {
	f := newTradeFixture(t, "OrderLocks")
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	const people, rounds = 4, 3
	goods := make([]string, 5)
	for i := range goods {
		goods[i] = f.product(fmt.Sprint("part ", i), 1, 200, nil)
		f.receive(goods[i], depot, 200, 1)
	}
	kit := f.product("kit", 0, 0, m{"product_type": "bundle"})
	f.madeOf(kit, map[string]float64{goods[4]: 1, goods[0]: 1})
	orders := make([][]string, people)
	for who := range orders {
		for round := range rounds {
			items := make([]any, 0, len(goods)+1)
			for i := range goods {
				items = append(items, orderLine(goods[(i*(who+1)+round)%len(goods)], 3, 10))
			}
			if who%2 == 1 {
				items = append([]any{orderLine(kit, 2, 5)}, items...)
			}
			orders[who] = append(orders[who], f.order(false, m{"warehouse_id": f.warehouse}, items...))
		}
	}
	press := func(who int, step string, call func() (busy bool, err error)) bool {
		for range 50 {
			busy, err := call()
			if err == nil {
				return true
			}
			if !busy {
				t.Errorf("person %d, %s: %v", who, step, err)
				return false
			}
		}
		t.Errorf("person %d, %s: never got a turn", who, step)
		return false
	}
	direct := func(err error) (bool, error) {
		var pgErr *pgconn.PgError
		return errors.As(err, &pgErr) && pgErr.Code == "40001", err
	}
	before := deadlocks(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for who := range people {
		wg.Go(func() {
			run := func(name string, req m) (out map[string]any) {
				press(who, name, func() (bool, error) {
					code := 0
					if code, out = f.post(name, req); code != http.StatusOK {
						return code == http.StatusInternalServerError, fmt.Errorf("%v", out)
					}
					return false, nil
				})
				return out
			}
			status := func(id, to string) {
				press(who, to, func() (bool, error) {
					_, err := f.sales.SalesOrders().Update(f.scope, id, m{"status": to})
					return direct(err)
				})
			}
			<-start
			for _, id := range orders[who] {
				status(id, "confirmed")
				sent := run("createSalesDelivery", m{"sales_order_id": id, "warehouse_id": depot, "dispatch_now": true, "lines": []any{
					m{"line": 3, "quantity": 2}, m{"line": 1, "quantity": 1}, m{"line": 2, "quantity": 3},
				}})
				invoice := run("invoiceSalesOrder", m{"sales_order_id": id, "lines": []any{m{"line": 4, "quantity": 1}, m{"line": 0, "quantity": 2}}})
				press(who, "void", func() (bool, error) {
					_, err := f.finance.Invoices().Update(f.scope, conv.AsString(invoice["invoice_id"]), m{"status": "voided"})
					return direct(err)
				})
				run("cancelSalesDelivery", m{"delivery_id": sent["delivery_id"], "reason": "not today"})
				status(id, "cancelled")
			}
		})
	}
	wg.Go(func() {
		<-start
		for round := range 2 * rounds {
			transfer := inventorytypes.CreateStockTransferRequest{
				ID: uuid.NewString(), FromWarehouseID: f.warehouse, ToWarehouseID: depot, ReceiveNow: round%2 == 0,
			}
			for i := range goods {
				transfer.Items = append(transfer.Items, inventorytypes.CreateStockTransferLine{ProductID: goods[len(goods)-1-i], Quantity: 1})
			}
			press(people, "transfer", func() (bool, error) {
				_, err := f.inventory.CreateStockTransfer(f.scope, transfer)
				return direct(err)
			})
			if transfer.ReceiveNow {
				continue
			}
			press(people, "cancel transfer", func() (bool, error) {
				_, err := f.inventory.CancelStockTransfer(f.scope, inventorytypes.StockTransferActionRequest{TransferID: transfer.ID})
				return direct(err)
			})
		}
	})
	close(start)
	wg.Wait()
	if circles := deadlocks(t) - before; circles > 0 {
		t.Errorf("%v transactions waited in a circle", circles)
	}
	for _, id := range goods {
		f.wantStock("all undone", id, 400, 0)
	}
}
