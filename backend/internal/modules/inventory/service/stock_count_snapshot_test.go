package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A count expects the stock the shelf held when its sheet was loaded: a sale
// rung up while the shelf is counted stays sold and is not booked as a count
// difference.
func TestStockCountExpectsTheStockWhenTheSheetWasLoaded(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	if getIntegrationDBURL(t) == "" {
		t.Skip("set INTEGRATION_DATABASE_URL to run the stock count snapshot test")
	}
	pool := testutil.OpenIntegrationPool(t, context.Background())
	f := newLedgerFixture(t, pool)
	move := func(ref string, delta float64) {
		t.Helper()
		if _, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
			MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: ref,
			Items: []types.StockUpdateItem{{ProductID: f.productID, WarehouseID: f.warehouse, QuantityChange: delta}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	move("opening", 10)
	sheet, err := f.svc.GetWarehouseStock(f.ctx, types.GetWarehouseStockRequest{WarehouseID: f.warehouse})
	if err != nil {
		t.Fatal(err)
	}
	if sheet.AsOf.IsZero() || len(sheet.Items) != 1 || sheet.Items[0].QuantityOnHand != 10 {
		t.Fatalf("count sheet = %+v", sheet)
	}
	time.Sleep(20 * time.Millisecond)
	move("sale-during-count", -3) // sold while the shelf is counted

	time.Sleep(20 * time.Millisecond)
	shelfCounted := time.Now() // this shelf was counted after the sale
	expectedAt := func(snapshot, countedAt string, counted float64) (float64, float64) {
		t.Helper()
		line := map[string]any{"product_id": f.productID, "counted_quantity": counted}
		if countedAt != "" {
			line["counted_at"] = countedAt
		}
		res, err := f.svc.CreateStockCount(f.ctx, types.CreateStockCountRequest{
			WarehouseID: f.warehouse, SnapshotAt: snapshot,
			Items: []map[string]any{line},
		})
		if err != nil {
			t.Fatal(err)
		}
		var exp, variance float64
		if err := pool.QueryRow(f.ctx, `SELECT expected_quantity::float8, variance::float8 FROM stock_count_items WHERE stock_count_id = $1`,
			res.StockCountID).Scan(&exp, &variance); err != nil {
			t.Fatal(err)
		}
		return exp, variance
	}
	expected := func(snapshot string, counted float64) (float64, float64) {
		t.Helper()
		return expectedAt(snapshot, "", counted)
	}
	// The shelf held 10 when it was counted, and 9 were found: one is missing.
	if exp, variance := expected(sheet.AsOf.Format(time.RFC3339Nano), 9); exp != 10 || variance != -1 {
		t.Fatalf("with the sheet's snapshot: expected %v variance %v, want 10 and -1", exp, variance)
	}
	// A line counted after the sale (its counted_at) expects what was left:
	// the 7 found on the shelf match.
	if exp, variance := expectedAt(sheet.AsOf.Format(time.RFC3339Nano), shelfCounted.Format(time.RFC3339Nano), 7); exp != 7 || variance != 0 {
		t.Fatalf("counted after the sale: expected %v variance %v, want 7 and 0", exp, variance)
	}
	// Without a snapshot the count expects the stock when it is recorded.
	if exp, variance := expected("", 9); exp != 7 || variance != 2 {
		t.Fatalf("without a snapshot: expected %v variance %v, want 7 and 2", exp, variance)
	}
	if _, err := f.svc.CreateStockCount(f.ctx, types.CreateStockCountRequest{
		WarehouseID: f.warehouse, SnapshotAt: time.Now().Add(-8 * 24 * time.Hour).Format(time.RFC3339),
	}); err == nil {
		t.Fatal("a count sheet loaded more than a week ago was accepted")
	}
}

func TestConcurrentStockCountApprovalsPostOneVariance(t *testing.T) {
	pool := testutil.OpenIntegrationPool(t, context.Background())
	f := newLedgerFixture(t, pool)
	if _, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
		MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: "opening",
		Items: []types.StockUpdateItem{{ProductID: f.productID, WarehouseID: f.warehouse, QuantityChange: 10}},
	}); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 2)
	for i := range ids {
		res, err := f.svc.CreateStockCount(f.ctx, types.CreateStockCountRequest{
			WarehouseID: f.warehouse, Items: []map[string]any{{"product_id": f.productID, "counted_quantity": 9}},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = res.StockCountID
	}

	blocker, err := pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = blocker.Rollback(f.ctx) }()
	if _, err := blocker.Exec(f.ctx, `SELECT id FROM stock_levels WHERE product_id = $1 FOR UPDATE`, f.productID); err != nil {
		t.Fatal(err)
	}

	results := make(chan error, len(ids))
	for _, id := range ids {
		go func() {
			_, err := f.svc.ApproveStockCount(f.ctx, types.ApproveStockCountRequest{StockCountID: id})
			results <- err
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		var blocked int
		if err := pool.QueryRow(f.ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND state = 'active' AND wait_event_type = 'Lock'
			  AND (query LIKE '%stock_levels%' OR query LIKE 'SELECT pg_advisory_xact_lock%')`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked == len(ids) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d approvals reached the posting locks", blocked)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := blocker.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}

	var approved, stale int
	for range ids {
		switch err := <-results; {
		case err == nil:
			approved++
		case apperr.IsConflict(err):
			stale++
		default:
			t.Fatal(err)
		}
	}
	if approved != 1 || stale != 1 {
		t.Fatalf("approvals = %d, stale counts = %d, want one each", approved, stale)
	}
	assertLedger(t, f.ctx, pool, f.productID, f.warehouse, 0, 9, 2)
}
