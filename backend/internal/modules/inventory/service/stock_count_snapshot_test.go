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

func TestOfflineSaleAfterApprovedStockCountIsOffset(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	if getIntegrationDBURL(t) == "" {
		t.Skip("set INTEGRATION_DATABASE_URL to run the offline sale reconciliation test")
	}
	pool := testutil.OpenIntegrationPool(t, context.Background())
	f := newLedgerFixture(t, pool)
	if _, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
		MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: "opening",
		Items: []types.StockUpdateItem{{ProductID: f.productID, WarehouseID: f.warehouse, QuantityChange: 10}},
	}); err != nil {
		t.Fatal(err)
	}
	offlineSoldAt := time.Now()
	time.Sleep(30 * time.Millisecond)
	countTime := time.Now()
	created, err := f.svc.CreateStockCount(f.ctx, types.CreateStockCountRequest{
		WarehouseID: f.warehouse,
		SnapshotAt:  countTime.Format(time.RFC3339Nano),
		Items:       []map[string]any{{"product_id": f.productID, "counted_quantity": 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(f.ctx, `UPDATE stock_counts SET status = 'approved', counted_at = $2, approved_at = $2 WHERE id = $1`,
		created.StockCountID, countTime); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(f.ctx, `UPDATE stock_levels SET quantity_on_hand = 8, quantity_available = 8 WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4`,
		f.tenantID, f.companyID, f.warehouse, f.productID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(f.ctx, `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, movement_type, quantity, moved_at, reference_type, reference_id)
		VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, 'adjustment', -2, $5, 'stock_count', $6)`,
		f.tenantID, f.companyID, f.productID, f.warehouse, countTime, created.StockCountID); err != nil {
		t.Fatal(err)
	}

	// Late offline sale of 2 arrives after the approved count already saw 8.
	if _, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceType: "sale", ReferenceID: "offline-sale-1",
		HappenedAt: offlineSoldAt,
		Items:      []types.StockUpdateItem{{ProductID: f.productID, WarehouseID: f.warehouse, QuantityChange: -2}},
	}); err != nil {
		t.Fatal(err)
	}
	var onHand, sumMov float64
	var reconcileRows int
	if err := pool.QueryRow(f.ctx, `SELECT quantity_on_hand::float8 FROM stock_levels WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4`,
		f.tenantID, f.companyID, f.warehouse, f.productID).Scan(&onHand); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity), 0)::float8, COUNT(*) FILTER (WHERE reference_type = 'stock_count_reconcile') FROM stock_movements WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4 AND deleted_at IS NULL`,
		f.tenantID, f.companyID, f.warehouse, f.productID).Scan(&sumMov, &reconcileRows); err != nil {
		t.Fatal(err)
	}
	if onHand != 8 || sumMov != 8 || reconcileRows != 1 {
		t.Fatalf("after late offline sale: onHand=%v sumMov=%v reconcileRows=%d; want 8, 8, 1", onHand, sumMov, reconcileRows)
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
