//go:build integration

package service_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type batchFixture struct {
	*invoiceStockFixture
	shop string
}

// newBatchFixture is a batch-tracked product with two warehouses.
func newBatchFixture(t *testing.T) *batchFixture {
	t.Helper()
	f := &batchFixture{invoiceStockFixture: newInvoiceStockFixture(t), shop: uuid.NewString()}
	f.exec(`UPDATE products SET track_batches = true WHERE id = $1`, f.product)
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Shop ' || left($1, 8))`, f.shop, f.tenantID, f.companyID)
	return f
}

func inDays(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }

func (f *batchFixture) tryMove(movementType, ref, warehouse string, delta float64, batches ...plugincaps.StockBatch) error {
	_, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
		TenantID: f.tenantID, CompanyID: f.companyID, MovementType: movementType, ReferenceID: ref,
		Items: []types.StockUpdateItem{{ProductID: f.product, WarehouseID: warehouse, QuantityChange: delta, Batches: batches}},
	})
	return err
}

func (f *batchFixture) move(movementType, ref, warehouse string, delta float64, batches ...plugincaps.StockBatch) {
	f.t.Helper()
	if err := f.tryMove(movementType, ref, warehouse, delta, batches...); err != nil {
		f.t.Fatalf("%s %s of %v: %v", movementType, ref, delta, err)
	}
}

// batch is a batch's total and status and its units in the main warehouse, the
// shop and in no recorded place.
func (f *batchFixture) batch(number string) (id string, total float64, status string, main, shop, unplaced float64) {
	f.t.Helper()
	if err := f.pool.QueryRow(f.ctx, `SELECT b.id, b.quantity::float8, b.status,
			COALESCE(SUM(p.quantity) FILTER (WHERE p.warehouse_id = $3), 0)::float8,
			COALESCE(SUM(p.quantity) FILTER (WHERE p.warehouse_id = $4), 0)::float8,
			COALESCE(SUM(p.quantity) FILTER (WHERE p.warehouse_id IS NULL), 0)::float8
		FROM batches b LEFT JOIN batch_stock p ON p.batch_id = b.id
		WHERE b.product_id = $1 AND b.batch_number = $2 GROUP BY b.id`, f.product, number, f.warehouse, f.shop).
		Scan(&id, &total, &status, &main, &shop, &unplaced); err != nil {
		f.t.Fatalf("batch %s: %v", number, err)
	}
	return id, total, status, main, shop, unplaced
}

func (f *batchFixture) wantBatch(step, number string, total, main, shop float64) string {
	f.t.Helper()
	id, gotTotal, _, gotMain, gotShop, _ := f.batch(number)
	if gotTotal != total || gotMain != main || gotShop != shop {
		f.t.Fatalf("%s: %s holds %v (main %v, shop %v), want %v (%v, %v)", step, number, gotTotal, gotMain, gotShop, total, main, shop)
	}
	return id
}

func units(number string, quantity float64) plugincaps.StockBatch {
	return plugincaps.StockBatch{BatchNumber: number, Quantity: quantity}
}

func TestBatchStockFollowsEveryMovement(t *testing.T) {
	f := newBatchFixture(t)
	f.move("goods_receipt", "gr-1", f.warehouse, 10, plugincaps.StockBatch{BatchNumber: "B1", Quantity: 6, ExpiryDate: inDays(30)}, plugincaps.StockBatch{BatchNumber: "B2", Quantity: 4})
	id := f.wantBatch("received", "B1", 6, 6, 0)

	f.move("sale", "s-1", f.warehouse, -3, units("B1", 1), units("B2", 2))
	f.move("sale", "s-1", f.warehouse, -3, units("B1", 1), units("B2", 2))
	f.wantBatch("sold, and sent again", "B1", 5, 5, 0)
	f.wantBatch("sold, and sent again", "B2", 2, 2, 0)
	f.move("void_reversal", "s-1-void", f.warehouse, 3, units("B1", 1), units("B2", 2))
	f.wantBatch("voided", "B2", 4, 4, 0)

	// A transfer moves the units, not the total; what is lost on the way
	// leaves the total only.
	transfer, err := f.svc.CreateStockTransfer(f.ctx, types.CreateStockTransferRequest{
		FromWarehouseID: f.warehouse, ToWarehouseID: f.shop,
		Items: []types.CreateStockTransferLine{{ProductID: f.product, Quantity: 4, BatchNumber: "B1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	action := types.StockTransferActionRequest{TransferID: transfer.TransferID}
	if _, err := f.svc.ShipStockTransfer(f.ctx, action); err != nil {
		t.Fatal(err)
	}
	f.wantBatch("shipped", "B1", 6, 2, 0)
	trace, err := f.svc.GetBatchTrace(f.ctx, types.GetBatchTraceRequest{BatchID: id})
	if err != nil || trace.InTransit != 4 || trace.Unrecorded != 0 {
		t.Fatalf("trace while in transit = %+v (%v), want 4 in transit", trace, err)
	}
	var lineID string
	if err := f.pool.QueryRow(f.ctx, `SELECT id FROM stock_transfer_items WHERE stock_transfer_id = $1`, transfer.TransferID).Scan(&lineID); err != nil {
		t.Fatal(err)
	}
	action.Items = []types.StockTransferReceiptLine{{ItemID: lineID, ReceivedQuantity: 3}}
	if _, err := f.svc.ReceiveStockTransfer(f.ctx, action); err != nil {
		t.Fatal(err)
	}
	f.wantBatch("received in the shop with one lost", "B1", 5, 2, 3)

	// A shipment that is cancelled comes back to where it left.
	back, err := f.svc.CreateStockTransfer(f.ctx, types.CreateStockTransferRequest{
		FromWarehouseID: f.shop, ToWarehouseID: f.warehouse,
		Items: []types.CreateStockTransferLine{{ProductID: f.product, Quantity: 2, BatchNumber: "B1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() error{
		func() error {
			_, err := f.svc.ShipStockTransfer(f.ctx, types.StockTransferActionRequest{TransferID: back.TransferID})
			return err
		},
		func() error {
			_, err := f.svc.CancelStockTransfer(f.ctx, types.StockTransferActionRequest{TransferID: back.TransferID})
			return err
		},
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	f.wantBatch("cancelled in transit", "B1", 5, 2, 3)

	// The shop cannot sell or ship what is in the main warehouse.
	if err := f.tryMove("sale", "s-2", f.shop, -4, units("B1", 4)); err == nil || !strings.Contains(err.Error(), "only 3 unit(s) in this warehouse") {
		t.Fatalf("selling units of another warehouse = %v", err)
	}
	if _, err := f.svc.CreateStockTransfer(f.ctx, types.CreateStockTransferRequest{
		FromWarehouseID: f.warehouse, ToWarehouseID: f.shop,
		Items: []types.CreateStockTransferLine{{ProductID: f.product, Quantity: 3, BatchNumber: "B1"}},
	}); err == nil || !strings.Contains(err.Error(), "only 2 unit(s) in this warehouse") {
		t.Fatalf("transferring units of another warehouse = %v", err)
	}
	f.move("adjustment", "adj-1", f.shop, -1, units("B1", 1))
	f.move("supplier_return", "ret-1", f.warehouse, -2, units("B1", 2))
	f.move("return_restock", "cr-1", f.shop, 1, units("B1", 1))
	f.wantBatch("adjusted, sent back and returned", "B1", 3, 0, 3)
	if err := f.tryMove("supplier_return", "ret-2", f.warehouse, -1, units("B1", 1)); !apperr.IsConflict(err) {
		t.Fatalf("sending back units that left the warehouse = %v, want conflict", err)
	}
	if err := f.tryMove("sale", "s-3", f.shop, -2, units("B1", 1)); err == nil || !strings.Contains(err.Error(), "must add up to 2") {
		t.Fatalf("batches short of the line = %v", err)
	}

	trace, err = f.svc.GetBatchTrace(f.ctx, types.GetBatchTraceRequest{BatchID: id})
	if err != nil {
		t.Fatal(err)
	}
	var carried []string
	sum := 0.0
	for _, m := range trace.Movements {
		carried, sum = append(carried, m.MovementType), sum+m.Quantity
	}
	want := "goods_receipt sale void_reversal transfer_out transfer_in transfer_out transfer_rollback adjustment supplier_return return_restock"
	if got := strings.Join(carried, " "); got != want || sum != 3 || trace.InTransit != 0 || trace.Unrecorded != 0 || len(trace.Places) != 1 {
		t.Fatalf("trace = %s (sum %v, %+v), want %s", got, sum, trace.Places, want)
	}
	var single, several int
	if err := f.pool.QueryRow(f.ctx, `SELECT COUNT(*) FILTER (WHERE batch_id = $1), COUNT(*) FILTER (WHERE batch_id IS NULL AND reference_id IN ('gr-1', 's-1', 's-1-void'))
		FROM stock_movements WHERE product_id = $2`, id, f.product).Scan(&single, &several); err != nil || single != 7 || several != 3 {
		t.Fatalf("movements naming the batch = %d, with several batches = %d (%v), want 7 and 3", single, several, err)
	}
}

// Units whose place was never recorded are used up where the batch is sold.
func TestBatchUnitsWithoutAPlaceAreTakenLast(t *testing.T) {
	f := newBatchFixture(t)
	f.move("goods_receipt", "gr-1", f.warehouse, 2, units("B1", 2))
	id, _, _, _, _, _ := f.batch("B1")
	f.exec(`UPDATE batches SET quantity = 7 WHERE id = $1`, id)
	f.exec(`INSERT INTO batch_stock (tenant_id, company_id, batch_id, quantity) VALUES ($1::uuid, $2, $3, 5)`, f.tenantID, f.companyID, id)
	f.move("sale", "s-1", f.warehouse, -3, units("B1", 3))
	if _, total, _, main, _, unplaced := f.batch("B1"); total != 4 || main != 0 || unplaced != 4 {
		t.Fatalf("after the sale: total %v, main %v, unplaced %v; want 4, 0, 4", total, main, unplaced)
	}
	trace, err := f.svc.GetBatchTrace(f.ctx, types.GetBatchTraceRequest{BatchID: id})
	if err != nil || trace.Unrecorded != 5 || len(trace.Places) != 1 || trace.Places[0].WarehouseID != "" {
		t.Fatalf("trace = %+v (%v), want 5 units no movement brought in", trace, err)
	}
	if err := f.tryMove("sale", "s-2", f.warehouse, -5, units("B1", 5)); err == nil || !strings.Contains(err.Error(), "only 4 unit(s) left") {
		t.Fatalf("selling more than the batch holds = %v", err)
	}
}

// oldMove is what the release before batch places writes when it receives or
// sells units of a batch: the batch's total and the goods on hand.
func (f *batchFixture) oldMove(number, warehouse string, delta float64) {
	f.t.Helper()
	f.exec(`INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity) VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, company_id, product_id, batch_number) WHERE deleted_at IS NULL DO UPDATE SET quantity = batches.quantity + EXCLUDED.quantity`,
		f.tenantID, f.companyID, f.product, number, delta)
	f.oldStock(warehouse, delta)
}

// newEmptyBatchFixture has no goods from before the product tracked batches.
func newEmptyBatchFixture(t *testing.T) *batchFixture {
	t.Helper()
	f := newBatchFixture(t)
	f.exec(`DELETE FROM stock_levels WHERE product_id = $1`, f.product)
	return f
}

func (f *batchFixture) oldStock(warehouse string, delta float64) {
	f.t.Helper()
	f.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
		VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, $5)
		ON CONFLICT (tenant_id, company_id, product_id, product_variant_id, warehouse_id) WHERE deleted_at IS NULL
		DO UPDATE SET quantity_on_hand = stock_levels.quantity_on_hand + $5, quantity_available = stock_levels.quantity_available + $5`,
		f.tenantID, f.companyID, f.product, warehouse, delta)
}

// wantPlaces checks what the screens show of a batch: its places and what is
// on its way add up to its total.
func (f *batchFixture) wantPlaces(step, number string, main, shop, unplaced, transit float64) {
	f.t.Helper()
	id, total, _, _, _, _ := f.batch(number)
	trace, err := f.svc.GetBatchTrace(f.ctx, types.GetBatchTraceRequest{BatchID: id})
	if err != nil {
		f.t.Fatal(err)
	}
	got := map[string]float64{}
	for _, place := range trace.Places {
		got[place.WarehouseID] += place.Quantity
	}
	if got[f.warehouse] != main || got[f.shop] != shop || got[""] != unplaced || trace.InTransit != transit || main+shop+unplaced+transit != total {
		f.t.Fatalf("%s: %s of %v is at main %v, shop %v, unplaced %v, in transit %v; want %v, %v, %v, %v", step, number, total,
			got[f.warehouse], got[f.shop], got[""], trace.InTransit, main, shop, unplaced, transit)
	}
}

// Between the migration that adds batch_stock and the restart, the old release
// still moves a batch's total without its places.
func TestBatchUnitsTheOldReleaseMoved(t *testing.T) {
	t.Run("received", func(t *testing.T) {
		f := newEmptyBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 2, units("B1", 2))
		f.oldMove("B1", f.warehouse, 5)
		f.oldMove("NEW", f.warehouse, 3)
		f.wantPlaces("received", "B1", 2, 0, 5, 0)
		f.wantPlaces("registered", "NEW", 0, 0, 3, 0)
		got, err := f.svc.GetSellableTracking(f.ctx, types.GetSellableTrackingRequest{ProductID: f.product, WarehouseID: f.warehouse, Quantity: 10})
		if err != nil || got.BatchShortfall != 0 || len(got.Batches) != 2 || got.Batches[0].Quantity != 7 || got.Batches[1].Quantity != 3 {
			t.Fatalf("sellable = %+v (%v), want 7 of B1 and 3 of NEW", got, err)
		}
		f.move("sale", "s-1", f.warehouse, -7, units("B1", 4), units("NEW", 3))
		f.wantPlaces("sold", "B1", 0, 0, 3, 0)
	})
	t.Run("sold from the only warehouse", func(t *testing.T) {
		f := newEmptyBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 6, units("B1", 6))
		f.oldMove("B1", f.warehouse, -4)
		f.wantPlaces("sold", "B1", 2, 0, 0, 0)
		f.move("goods_receipt", "gr-2", f.shop, 3, units("B1", 3))
		if err := f.tryMove("sale", "s-1", f.shop, -4, units("B1", 4)); err == nil || !strings.Contains(err.Error(), "only 3 unit(s) in this warehouse") {
			t.Fatalf("selling units that are gone = %v", err)
		}
		f.wantPlaces("received again", "B1", 2, 3, 0, 0)
	})
	t.Run("sold from one of two warehouses", func(t *testing.T) {
		f := newEmptyBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 6, units("B1", 6))
		f.move("goods_receipt", "gr-2", f.shop, 4, units("B1", 4))
		f.oldMove("B1", f.shop, -3)
		f.wantPlaces("sold", "B1", 6, 1, 0, 0)
		f.move("sale", "s-1", f.warehouse, -6, units("B1", 6))
		f.wantBatch("the other warehouse sells its own", "B1", 1, 0, 1)
	})
	transfer := func(f *batchFixture, number, status string, quantity float64) string {
		f.t.Helper()
		id, _, _, _, _, _ := f.batch(number)
		transferID := uuid.NewString()
		f.exec(`INSERT INTO stock_transfers (id, tenant_id, company_id, from_warehouse_id, to_warehouse_id, status) VALUES ($1, $2::uuid, $3, $4, $5, $6)`,
			transferID, f.tenantID, f.companyID, f.warehouse, f.shop, status)
		f.exec(`INSERT INTO stock_transfer_items (id, tenant_id, company_id, stock_transfer_id, product_id, batch_id, quantity) VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, $6)`,
			f.tenantID, f.companyID, transferID, f.product, id, quantity)
		f.exec(`INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, quantity, movement_type, reference_type, reference_id, moved_at)
			VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, 'transfer_out', 'stock_transfer', $6, now())`,
			f.tenantID, f.companyID, f.product, f.warehouse, -quantity, transferID)
		f.oldStock(f.warehouse, -quantity)
		if status == "received" {
			f.oldStock(f.shop, quantity)
		}
		return transferID
	}
	t.Run("shipped", func(t *testing.T) {
		f := newEmptyBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 10, units("B1", 10))
		transferID := transfer(f, "B1", "in_transit", 4)
		f.wantPlaces("shipped", "B1", 6, 0, 0, 4)
		if _, err := f.svc.ReceiveStockTransfer(f.ctx, types.StockTransferActionRequest{TransferID: transferID}); err != nil {
			t.Fatal(err)
		}
		f.wantPlaces("received", "B1", 6, 4, 0, 0)
		f.wantBatch("received", "B1", 10, 6, 4)
	})
	t.Run("shipped and received", func(t *testing.T) {
		f := newEmptyBatchFixture(t)
		f.move("goods_receipt", "gr-1", f.warehouse, 10, units("B1", 10))
		f.move("goods_receipt", "gr-2", f.shop, 1, units("B2", 1))
		transfer(f, "B1", "received", 4)
		got, err := f.svc.GetSellableTracking(f.ctx, types.GetSellableTrackingRequest{ProductID: f.product, WarehouseID: f.shop, Quantity: 5})
		if err != nil || got.BatchShortfall != 0 {
			t.Fatalf("sellable in the shop = %+v (%v), want 4 of B1 and 1 of B2", got, err)
		}
		f.move("sale", "s-1", f.shop, -3, units("B1", 3))
		f.wantBatch("the shop sold what was moved to it", "B1", 7, 7, 0)
		f.oldStock(f.shop, 5) // goods no batch accounts for
		if err := f.tryMove("sale", "s-2", f.shop, -2, units("B1", 2)); err == nil || !strings.Contains(err.Error(), "only 1 unit(s) in this warehouse") {
			t.Fatalf("selling what the main warehouse still has = %v", err)
		}
	})
}

func TestSellableTrackingSuggestsEarliestExpiryFirst(t *testing.T) {
	f := newBatchFixture(t)
	f.exec(`UPDATE products SET track_serial_numbers = true WHERE id = $1`, f.product)
	for i, b := range []plugincaps.StockBatch{
		{BatchNumber: "NODATE", Quantity: 9}, {BatchNumber: "LATER", Quantity: 5, ExpiryDate: inDays(60)},
		{BatchNumber: "SOON", Quantity: 2, ExpiryDate: inDays(5)}, {BatchNumber: "EXPIRED", Quantity: 3, ExpiryDate: inDays(-2)},
		{BatchNumber: "HELD", Quantity: 3, ExpiryDate: inDays(3)},
	} {
		f.move("goods_receipt", "gr-"+string(rune('a'+i)), f.warehouse, b.Quantity, b)
	}
	f.move("goods_receipt", "gr-shop", f.shop, 4, plugincaps.StockBatch{BatchNumber: "SHOP", Quantity: 4, ExpiryDate: inDays(1)})
	held, _, _, _, _, _ := f.batch("HELD")
	if _, err := f.svc.SetBatchHold(f.ctx, types.SetBatchHoldRequest{BatchID: held, Hold: true, Reason: "recalled"}); err != nil {
		t.Fatal(err)
	}
	for sn, state := range map[string][2]string{"SN-1": {"available", f.warehouse}, "SN-2": {"sold", f.warehouse}, "SN-3": {"available", f.shop}} {
		f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
			VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, $6)`, f.tenantID, f.companyID, f.product, state[1], sn, state[0])
	}
	got, err := f.svc.GetSellableTracking(f.ctx, types.GetSellableTrackingRequest{ProductID: f.product, WarehouseID: f.warehouse, Quantity: 20})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, b := range got.Batches {
		order = append(order, b.BatchNumber)
	}
	if strings.Join(order, " ") != "SOON LATER NODATE" || got.Batches[0].SuggestedQuantity != 2 || got.Batches[1].SuggestedQuantity != 5 ||
		got.Batches[2].SuggestedQuantity != 9 || got.BatchShortfall != 4 {
		t.Fatalf("batches = %+v (short %v)", got.Batches, got.BatchShortfall)
	}
	if !got.TracksSerials || got.SerialCount != 1 || len(got.Serials) != 1 || got.Serials[0].SerialNumber != "SN-1" {
		t.Fatalf("serials = %+v (%d), want SN-1 only", got.Serials, got.SerialCount)
	}
	for number, want := range map[string]string{"HELD": "is on hold", "EXPIRED": "expired on"} {
		if err := f.tryMove("sale", "s-"+number, f.warehouse, -1, units(number, 1)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("selling %s = %v, want %q", number, err, want)
		}
		f.move("adjustment", "adj-"+number, f.warehouse, -1, units(number, 1))
	}
	if _, _, status, _, _, _ := f.batch("HELD"); status != "on_hold" {
		t.Fatalf("a write-off released the hold: %s", status)
	}
	if out, err := f.svc.SetBatchHold(f.ctx, types.SetBatchHoldRequest{BatchID: held}); err != nil || out.Status != "active" {
		t.Fatalf("release = %+v (%v)", out, err)
	}
	f.move("sale", "s-released", f.warehouse, -1, units("HELD", 1))
}

func TestBatchStockTwoAtOnce(t *testing.T) {
	f := newBatchFixture(t)
	run := func(a, b func() error) (errs []error) {
		var wg sync.WaitGroup
		results := make([]error, 2)
		for i, fn := range []func() error{a, b} {
			wg.Add(1)
			go func() { defer wg.Done(); results[i] = fn() }()
		}
		wg.Wait()
		return results
	}
	for _, err := range run(
		func() error { return f.tryMove("goods_receipt", "gr-1", f.warehouse, 3, units("NEW", 3)) },
		func() error { return f.tryMove("goods_receipt", "gr-2", f.shop, 2, units("NEW", 2)) },
	) {
		if err != nil {
			t.Fatalf("two first receipts of one batch: %v", err)
		}
	}
	f.wantBatch("both received", "NEW", 5, 3, 2)
	refused := 0
	for _, err := range run(
		func() error { return f.tryMove("sale", "s-1", f.warehouse, -2, units("NEW", 2)) },
		func() error { return f.tryMove("sale", "s-2", f.warehouse, -2, units("NEW", 2)) },
	) {
		if err != nil {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("%d of two sales of the last units were refused, want 1", refused)
	}
	f.wantBatch("sold once", "NEW", 3, 1, 2)
}

func TestBatchReadsStayInTheirCompany(t *testing.T) {
	f, other := newBatchFixture(t), newBatchFixture(t)
	f.move("goods_receipt", "gr-1", f.warehouse, 3, units("B1", 3))
	id, _, _, _, _, _ := f.batch("B1")
	// The same tenant's other company, and another tenant.
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Sister', 'USD')`, "sister-"+f.companyID, f.tenantID)
	sister := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: "sister-" + f.companyID, UserID: "u", Role: "tenant_admin"})
	for name, ctx := range map[string]struct {
		run func() error
	}{
		"trace from another tenant": {func() error {
			_, err := other.svc.GetBatchTrace(other.ctx, types.GetBatchTraceRequest{BatchID: id})
			return err
		}},
		"trace from another company": {func() error {
			_, err := f.svc.GetBatchTrace(sister, types.GetBatchTraceRequest{BatchID: id})
			return err
		}},
		"hold from another company": {func() error {
			_, err := f.svc.SetBatchHold(sister, types.SetBatchHoldRequest{BatchID: id, Hold: true, Reason: "x"})
			return err
		}},
	} {
		if err := ctx.run(); !apperr.IsNotFound(err) {
			t.Fatalf("%s = %v, want not found", name, err)
		}
	}
	places, err := f.svc.ListBatchStock(sister, types.ListBatchStockRequest{BatchIDs: []string{id}})
	if err != nil || len(places.Places) != 0 {
		t.Fatalf("batch stock from another company = %+v (%v)", places, err)
	}
	if places, err = f.svc.ListBatchStock(f.ctx, types.ListBatchStockRequest{BatchIDs: []string{id}}); err != nil || len(places.Places) != 1 || places.Places[0].Quantity != 3 {
		t.Fatalf("batch stock = %+v (%v)", places, err)
	}
}

// Batches from before the migration go to the one warehouse that stocks the
// product, less what is in transit; with several, their place stays open.
func TestBatchStockMigrationPlacesExistingUnits(t *testing.T) {
	f := newBatchFixture(t)
	f.exec(`INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity) VALUES ($1, $2::uuid, $3, $4, 'OLD', 10)`,
		"old-"+f.companyID, f.tenantID, f.companyID, f.product)
	f.exec(`INSERT INTO stock_transfers (id, tenant_id, company_id, from_warehouse_id, to_warehouse_id, status) VALUES ($1, $2::uuid, $3, $4, $5, 'in_transit')`,
		"tr-"+f.companyID, f.tenantID, f.companyID, f.warehouse, f.shop)
	f.exec(`INSERT INTO stock_transfer_items (id, tenant_id, company_id, stock_transfer_id, product_id, batch_id, quantity) VALUES ($1, $2::uuid, $3, $4, $5, $6, 4)`,
		uuid.NewString(), f.tenantID, f.companyID, "tr-"+f.companyID, f.product, "old-"+f.companyID)
	// Consolidated from 20261222170100_erp_batch_stock.sql
	backfill := `DO $erp$
BEGIN
    CREATE INDEX IF NOT EXISTS stock_movements_batch_id_idx ON stock_movements (batch_id) WHERE batch_id IS NOT NULL;

    INSERT INTO batch_stock (tenant_id, company_id, batch_id, product_variant_id, warehouse_id, quantity)
    SELECT placed.tenant_id, placed.company_id, placed.id, placed.variant_id, placed.warehouse_id, placed.quantity
    FROM (
        SELECT b.tenant_id, b.company_id, b.id,
               CASE WHEN COUNT(DISTINCT COALESCE(sl.product_variant_id, '')) = 1 THEN MAX(sl.product_variant_id) END AS variant_id,
               CASE WHEN COUNT(DISTINCT sl.warehouse_id) = 1 THEN MAX(sl.warehouse_id) END AS warehouse_id,
               b.quantity - COALESCE((
                   SELECT SUM(i.quantity)
                   FROM stock_transfer_items i
                   JOIN stock_transfers t ON t.id = i.stock_transfer_id
                   WHERE i.batch_id = b.id AND i.deleted_at IS NULL AND t.deleted_at IS NULL
                     AND LOWER(COALESCE(t.status, '')) = 'in_transit'
               ), 0) AS quantity
        FROM batches b
        LEFT JOIN stock_levels sl
          ON sl.tenant_id = b.tenant_id AND sl.company_id = b.company_id AND sl.product_id = b.product_id
         AND sl.deleted_at IS NULL AND sl.quantity_on_hand > 0
        WHERE b.deleted_at IS NULL AND b.quantity > 0
          AND NOT EXISTS (SELECT 1 FROM batch_stock s WHERE s.batch_id = b.id)
        GROUP BY b.id
    ) placed
    WHERE placed.quantity > 0;
END
$erp$;`
	for range 2 {
		f.exec(backfill)
	}
	f.wantBatch("one warehouse", "OLD", 10, 6, 0)

	f.move("goods_receipt", "gr-shop", f.shop, 1, units("SHOP", 1))
	f.exec(`INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity) VALUES ($1, $2::uuid, $3, $4, 'OLD2', 8)`,
		"old2-"+f.companyID, f.tenantID, f.companyID, f.product)
	f.exec(backfill)
	if _, _, _, main, shop, unplaced := f.batch("OLD2"); main != 0 || shop != 0 || unplaced != 8 {
		t.Fatalf("several warehouses: main %v, shop %v, unplaced %v; want 8 unplaced", main, shop, unplaced)
	}
	f.wantBatch("placed once", "OLD", 10, 6, 0)
}
