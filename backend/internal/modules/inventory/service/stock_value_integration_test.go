//go:build integration

package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	inventoryrepo "github.com/LinearBits/linear-erp/internal/modules/inventory/repository"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// stockValueFixture is a company four hours ahead of UTC, so its days end at
// 20:00 UTC and a UTC day boundary would put movements on the wrong day.
type stockValueFixture struct {
	*invoiceStockFixture
	loc   *time.Location
	today time.Time
}

func newStockValueFixture(t *testing.T) *stockValueFixture {
	t.Helper()
	f := &stockValueFixture{invoiceStockFixture: newInvoiceStockFixture(t)}
	loc, err := time.LoadLocation("Asia/Dubai")
	if err != nil {
		t.Fatal(err)
	}
	f.loc = loc
	y, m, d := time.Now().In(loc).Date()
	f.today = time.Date(y, m, d, 0, 0, 0, 0, loc)
	f.exec(`UPDATE companies SET timezone = 'Asia/Dubai' WHERE id = $1`, f.companyID)
	t.Cleanup(func() {
		for _, table := range []string{"stock_value_positions", "stock_value_days"} {
			_, _ = f.pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
	})
	// The fixture's opening receipt: 100 at 4, five days ago.
	f.exec(`UPDATE stock_movements SET moved_at = $2, created_at = $2 WHERE company_id = $1`, f.companyID, f.at(5, 12))
	return f
}

// at is an hour of the day daysAgo.
func (f *stockValueFixture) at(daysAgo, hour int) time.Time {
	return f.today.AddDate(0, 0, -daysAgo).Add(time.Duration(hour) * time.Hour)
}

func (f *stockValueFixture) day(daysAgo int) string {
	return f.today.AddDate(0, 0, -daysAgo).Format(time.DateOnly)
}

// move moves stock and dates the movement: when it happened and when it was entered.
func (f *stockValueFixture) move(movementType string, delta, cost float64, moved, entered time.Time) {
	f.t.Helper()
	ref := uuid.NewString()
	item := types.StockUpdateItem{ProductID: f.product, WarehouseID: f.warehouse, QuantityChange: delta}
	if cost > 0 {
		item.UnitCost, item.UnitCostProvided = cost, true
	}
	if _, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
		TenantID: f.tenantID, CompanyID: f.companyID, MovementType: movementType,
		ReferenceType: movementType, ReferenceID: ref, Items: []types.StockUpdateItem{item},
	}); err != nil {
		f.t.Fatalf("%s of %v: %v", movementType, delta, err)
	}
	f.exec(`UPDATE stock_movements SET moved_at = $2, created_at = $3 WHERE reference_id = $1`, ref, moved, entered)
}

// record records the closing value of the day, ten minutes after it ended.
func (f *stockValueFixture) record(daysAgo int) {
	f.t.Helper()
	at := f.at(daysAgo-1, 0).Add(10 * time.Minute)
	done, err := f.svc.RecordStockValueDay(f.ctx, at)
	if err != nil || !done {
		f.t.Fatalf("record %s = %v, %v", f.day(daysAgo), done, err)
	}
	f.exec(`UPDATE stock_value_days SET taken_at = $3 WHERE company_id = $1 AND snapshot_date = $2::date`, f.companyID, f.day(daysAgo), at)
}

func (f *stockValueFixture) asOf(daysAgo int) *types.GetStockValueAsOfResponse {
	f.t.Helper()
	out, err := f.svc.GetStockValueAsOf(f.ctx, types.GetStockValueAsOfRequest{AsOf: f.day(daysAgo)})
	if err != nil {
		f.t.Fatalf("stock value as of %s: %v", f.day(daysAgo), err)
	}
	return out
}

func (f *stockValueFixture) want(step string, daysAgo int, quantity, value float64, estimated bool) *types.GetStockValueAsOfResponse {
	f.t.Helper()
	out := f.asOf(daysAgo)
	var held float64
	for _, row := range out.Rows {
		held += row.Quantity
	}
	if held != quantity || out.TotalValue != value || out.Estimated != estimated {
		f.t.Fatalf("%s, %s: %v units worth %v (estimated %v), want %v worth %v (%v)", step, f.day(daysAgo), held, out.TotalValue, out.Estimated, quantity, value, estimated)
	}
	return out
}

func (f *stockValueFixture) count(query string) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, query, f.companyID).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestStockValueAsOfAPastDay(t *testing.T) {
	f := newStockValueFixture(t)
	f.record(4)
	f.move("goods_receipt", 100, 6, f.at(3, 10), f.at(3, 10))
	f.record(3)
	// 23:30 on the day, and 01:00 on the next: the same day in UTC.
	f.move("sale", -20, 0, f.at(2, 23).Add(30*time.Minute), f.at(2, 23).Add(30*time.Minute))
	f.record(2)
	f.move("sale", -10, 0, f.at(1, 1), f.at(1, 1))
	// A landed cost raises the average without moving stock.
	f.exec(`UPDATE products SET cost_price = 5.5 WHERE id = $1`, f.product)
	f.record(1)

	f.want("recorded", 4, 100, 400, false)
	f.want("a later receipt does not change it", 3, 200, 1000, false)
	f.want("the day ends at the company's midnight", 2, 180, 900, false)
	f.want("the landed cost counts from its day", 1, 170, 935, false)
	f.want("today is live", 0, 170, 935, false)
	f.want("before the first recorded day", 5, 100, 400, true)
	f.want("before any stock", 6, 0, 0, true)

	// A receipt entered now for a day already closed.
	f.move("goods_receipt", 10, 7, f.at(3, 12), time.Now())
	late := f.want("the closed day keeps its value", 3, 200, 1000, false)
	if late.LateEntries != (types.StockValueLateEntries{Count: 1, Quantity: 10, Value: 70}) || late.ClosingValue != 1070 {
		t.Fatalf("late entries = %+v, closing value %v", late.LateEntries, late.ClosingValue)
	}
	if before := f.asOf(4); before.LateEntries.Count != 0 || before.ClosingValue != 400 {
		t.Fatalf("the day before the late receipt = %+v", before)
	}

	// A day the job missed is worked back from the next one.
	f.exec(`DELETE FROM stock_value_days WHERE company_id = $1 AND snapshot_date = $2::date`, f.companyID, f.day(2))
	f.exec(`DELETE FROM stock_value_positions WHERE company_id = $1 AND snapshot_date = $2::date`, f.companyID, f.day(2))
	missed := f.want("a missed day", 2, 180, 990, true)
	if missed.LateEntries.Count != 1 || !missed.ValuedAt.Equal(f.at(0, 0).Add(10*time.Minute)) {
		t.Fatalf("missed day = %+v", missed)
	}

	live, err := f.svc.CalculateInventoryValuation(f.ctx, types.CalculateInventoryValuationRequest{})
	if err != nil || live.TotalValuation != f.asOf(0).ClosingValue {
		t.Fatalf("today = %v, the live valuation %+v (%v)", f.asOf(0).ClosingValue, live, err)
	}
	for _, asOf := range []string{"", "31/12/2026", f.today.AddDate(0, 0, 1).Format(time.DateOnly)} {
		if _, err := f.svc.GetStockValueAsOf(f.ctx, types.GetStockValueAsOfRequest{AsOf: asOf}); apperr.HTTPStatus(err) != 422 {
			t.Fatalf("as of %q = %v", asOf, err)
		}
	}
}

func TestStockValueDayIsRecordedOnce(t *testing.T) {
	f := newStockValueFixture(t)
	days := `SELECT COUNT(*) FROM stock_value_days WHERE company_id = $1`
	positions := `SELECT COUNT(*) FROM stock_value_positions WHERE company_id = $1`
	at := f.at(0, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	recorded := 0
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := f.svc.RecordStockValueDay(f.ctx, at)
			if err != nil {
				t.Errorf("record: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if done {
				recorded++
			}
		}()
	}
	wg.Wait()
	if recorded != 1 || f.count(days) != 1 || f.count(positions) != 1 {
		t.Fatalf("recorded %d times: %d days, %d positions", recorded, f.count(days), f.count(positions))
	}

	// Nothing changed since: the next day needs no new position.
	if done, err := f.svc.RecordStockValueDay(f.ctx, at.AddDate(0, 0, 1)); err != nil || !done || f.count(days) != 2 || f.count(positions) != 1 {
		t.Fatalf("an unchanged day = %v, %v: %d days, %d positions", done, err, f.count(days), f.count(positions))
	}
	// Selling out is a change; staying out is not.
	f.move("sale", -100, 0, f.at(-1, 12), f.at(-1, 12))
	for _, next := range []int{2, 3} {
		if _, err := f.svc.RecordStockValueDay(f.ctx, at.AddDate(0, 0, next)); err != nil {
			t.Fatal(err)
		}
	}
	if f.count(days) != 4 || f.count(positions) != 2 {
		t.Fatalf("after selling out: %d days, %d positions", f.count(days), f.count(positions))
	}
}

func TestStockValueCountsGoodsOnTheirWay(t *testing.T) {
	f := newStockValueFixture(t)
	shop := uuid.NewString()
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Shop ' || left($1, 8))`, shop, f.tenantID, f.companyID)
	ship := func() string {
		transfer, err := f.svc.CreateStockTransfer(f.ctx, types.CreateStockTransferRequest{
			FromWarehouseID: f.warehouse, ToWarehouseID: shop,
			Items: []types.CreateStockTransferLine{{ProductID: f.product, Quantity: 10}},
		})
		if err != nil {
			t.Fatalf("create transfer: %v", err)
		}
		if _, err := f.svc.ShipStockTransfer(f.ctx, types.StockTransferActionRequest{TransferID: transfer.TransferID}); err != nil {
			t.Fatalf("ship: %v", err)
		}
		return transfer.TransferID
	}
	arrived, lost := ship(), ship()
	f.exec(`UPDATE stock_movements SET moved_at = $2, created_at = $2 WHERE company_id = $1 AND movement_type = 'transfer_out'`, f.companyID, f.at(3, 12))
	if _, err := f.svc.ReceiveStockTransfer(f.ctx, types.StockTransferActionRequest{TransferID: arrived}); err != nil {
		t.Fatalf("receive: %v", err)
	}
	f.exec(`UPDATE stock_movements SET moved_at = $2, created_at = $2 WHERE company_id = $1 AND movement_type = 'transfer_in'`, f.companyID, f.at(1, 12))
	f.exec(`UPDATE stock_transfers SET status = 'received', updated_at = $2 WHERE id = $1`, lost, f.at(2, 12))

	for _, want := range []struct {
		daysAgo                 int
		inWarehouses, inTransit float64
	}{{4, 400, 0}, {3, 320, 80}, {2, 320, 40}, {1, 360, 0}} {
		out := f.want("transfer", want.daysAgo, want.inWarehouses/4, want.inWarehouses, true)
		if out.InTransitValue != want.inTransit || out.ClosingValue != want.inWarehouses+want.inTransit {
			t.Fatalf("%s: %v in transit, %v in all, want %v", out.AsOf, out.InTransitValue, out.ClosingValue, want.inTransit)
		}
	}
}

func TestStockValueJobRecordsEachCompanyInItsOwnTenant(t *testing.T) {
	mine, other := newStockValueFixture(t), newStockValueFixture(t)
	enabled := func(_ context.Context, tenantID, _ string) bool { return tenantID == mine.tenantID }
	job := inventoryrepo.NewStockValueJob(mine.pool, mine.svc, enabled)
	if n, err := job.RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("first run recorded %d (%v)", n, err)
	}
	if n, err := job.RunOnce(context.Background()); err != nil || n != 0 {
		t.Fatalf("second run recorded %d (%v)", n, err)
	}
	days := `SELECT COUNT(*) FROM stock_value_days WHERE company_id = $1`
	if mine.count(days) != 1 || other.count(days) != 0 {
		t.Fatalf("days = %d mine, %d of a tenant without inventory", mine.count(days), other.count(days))
	}
	foreign := tenant.WithScope(context.Background(), tenant.Scope{TenantID: other.tenantID, CompanyID: mine.companyID, UserID: "other", Role: "tenant_admin"})
	if out, err := mine.svc.GetStockValueAsOf(foreign, types.GetStockValueAsOfRequest{AsOf: mine.day(1)}); err == nil && len(out.Rows) > 0 {
		t.Fatalf("another tenant read %+v", out.Rows)
	}
}
