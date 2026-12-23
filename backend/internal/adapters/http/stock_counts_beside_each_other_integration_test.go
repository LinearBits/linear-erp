//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

const countedLater = "counted later"

// One item of a long count is counted again on its own meanwhile. The later
// look at the shelf stays, whatever the long count said before it.
func TestLaterStockCountOfTheSameItemStays(t *testing.T) {
	r := newCountRoom(t)
	rice, tea := r.item("Rice", nil), r.item("Tea", nil)
	for _, product := range []string{rice, tea} {
		r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 10})
	}
	long := r.start(counterOne, nil)
	r.saved(counterOne, long, map[string]any{"product_id": rice, "counted_quantity": 10})
	r.saved(counterOne, long, map[string]any{"product_id": tea, "counted_quantity": 12})

	spot := r.start(counterTwo, map[string]any{"count_type": "cycle_count"})
	r.saved(counterTwo, spot, map[string]any{"product_id": rice, "counted_quantity": 9})
	r.saved(counterTwo, spot, map[string]any{"product_id": tea, "counted_quantity": 10})
	r.finish(counterTwo, spot, nil)
	r.call(http.StatusOK, counterTwo, "approveStockCount", map[string]any{"stock_count_id": spot})
	r.wantOnHand("after the later count", rice, 9)

	r.refused(counterOne, "completeStockCount", map[string]any{"stock_count_id": long}, countedLater)
	r.saved(counterOne, long, map[string]any{"product_id": rice, "counted_quantity": 9})
	r.saved(counterOne, long, map[string]any{"product_id": tea, "counted_quantity": 10})
	r.finish(counterOne, long, nil)
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": long})
	r.wantOnHand("after both", rice, 9)
	r.wantOnHand("after both", tea, 10)
}

// The first count waits for approval while the item is counted again and is
// found to be what the books say.
func TestStockCountWaitingWhileTheItemIsCountedAgain(t *testing.T) {
	r := newCountRoom(t)
	rice := r.item("Rice", nil)
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: rice, QuantityChange: 10})
	waiting := r.start(counterOne, nil)
	r.saved(counterOne, waiting, map[string]any{"product_id": rice, "counted_quantity": 7})
	r.finish(counterOne, waiting, nil)
	again := r.start(counterTwo, nil)
	r.saved(counterTwo, again, map[string]any{"product_id": rice, "counted_quantity": 10})
	r.finish(counterTwo, again, nil)
	r.call(http.StatusOK, counterTwo, "approveStockCount", map[string]any{"stock_count_id": again})
	r.refused(counterOne, "approveStockCount", map[string]any{"stock_count_id": waiting}, countedLater)
	r.wantOnHand("the later count", rice, 10)
}

// A count is finished, or recorded in one go, while the approval of another one
// of the same shelf is being written: the shortage both found is taken off once.
func TestStockCountFinishedDuringAnotherApproval(t *testing.T) {
	for name, count := range map[string]func(r *countRoom, rice string) func() (string, error){
		"finished": func(r *countRoom, rice string) func() (string, error) {
			second := r.start(counterTwo, nil)
			r.saved(counterTwo, second, map[string]any{"product_id": rice, "counted_quantity": 8})
			return func() (string, error) {
				_, err := r.stock.CompleteStockCount(r.scope, inventorytypes.CompleteStockCountRequest{StockCountID: second})
				return second, err
			}
		},
		"recorded in one go": func(r *countRoom, rice string) func() (string, error) {
			return func() (string, error) {
				out, err := r.stock.CreateStockCount(r.scope, inventorytypes.CreateStockCountRequest{
					WarehouseID: r.warehouseID, Items: []map[string]any{{"product_id": rice, "counted_quantity": 8}},
				})
				if err != nil {
					return "", err
				}
				return out.StockCountID, nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newCountRoom(t)
			rice := r.item("Rice", nil)
			r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: rice, QuantityChange: 10})
			first := r.start(counterOne, nil)
			r.saved(counterOne, first, map[string]any{"product_id": rice, "counted_quantity": 8})
			r.finish(counterOne, first, nil)
			finish := count(r, rice)
			type result struct {
				id  string
				err error
			}
			finished := make(chan result, 1)
			if err := <-runInTx(r.scope, r.db, func(ctx context.Context) error {
				if _, err := r.stock.ApproveStockCount(ctx, inventorytypes.ApproveStockCountRequest{StockCountID: first}); err != nil {
					return err
				}
				go func() {
					id, err := finish()
					finished <- result{id, err}
				}()
				select {
				case early := <-finished:
					finished <- early
				case <-time.After(500 * time.Millisecond):
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			second := <-finished
			if second.err != nil {
				t.Fatal(second.err)
			}
			r.call(http.StatusOK, counterTwo, "approveStockCount", map[string]any{"stock_count_id": second.id})
			r.wantOnHand("after both", rice, 8)
		})
	}
}
