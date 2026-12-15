package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordingStockLockPort struct {
	plugincaps.CRUDPort
	locked  []types.StockKey
	queries []map[string]any
}

type recordingStockAdvisoryTx struct {
	pgx.Tx
	keys []string
}

func (tx *recordingStockAdvisoryTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	tx.keys = append(tx.keys, args[0].(string))
	return pgconn.CommandTag{}, nil
}

func (p *recordingStockLockPort) ListForUpdate(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	p.queries = append(p.queries, filters)
	variantID, _ := filters["product_variant_id"].(string)
	p.locked = append(p.locked, types.StockKey{
		ProductID: filters["product_id"].(string), VariantID: variantID, WarehouseID: filters["warehouse_id"].(string),
	})
	return nil, 0, nil
}

func TestLockStockLevelTargetsProductRowWithoutVariants(t *testing.T) {
	port := &recordingStockLockPort{CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	svc := NewService(inventoryTestDeps(port)).(*DefaultService)
	_, err := svc.lockStockLevel(context.Background(), "t1", "c1", types.StockKey{ProductID: "p1", WarehouseID: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(port.queries) != 1 {
		t.Fatalf("stock lookup made %d locking queries, want one", len(port.queries))
	}
	variant, present := port.queries[0]["product_variant_id"]
	if !present || variant != nil {
		t.Fatalf("product stock lookup did not filter variant IS NULL: %v", port.queries[0])
	}
}

func TestBatchLockStockLevelsUsesStableOrder(t *testing.T) {
	port := &recordingStockLockPort{CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	svc := NewService(inventoryTestDeps(port)).(*DefaultService)
	cmds := []stockMutationCommand{
		{ProductID: "p2", WarehouseID: "w2", VariantID: "v2"},
		{ProductID: "p1", WarehouseID: "w1", VariantID: "v1"},
		{ProductID: "p1", WarehouseID: "w1", VariantID: "v2"},
	}
	if _, err := svc.batchLockStockLevels(context.Background(), "t1", "c1", cmds); err != nil {
		t.Fatal(err)
	}
	first := append([]types.StockKey(nil), port.locked...)
	port.locked = nil
	for i, j := 0, len(cmds)-1; i < j; i, j = i+1, j-1 {
		cmds[i], cmds[j] = cmds[j], cmds[i]
	}
	if _, err := svc.batchLockStockLevels(context.Background(), "t1", "c1", cmds); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, port.locked) {
		t.Fatalf("stock row lock order changed with request order: %v then %v", first, port.locked)
	}
}

func TestBatchLockMissingStockLevelsSerializesFirstWrites(t *testing.T) {
	port := &recordingStockLockPort{CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository())}
	svc := NewService(inventoryTestDeps(port)).(*DefaultService)
	tx := &recordingStockAdvisoryTx{}
	ctx := db.ContextWithTx(context.Background(), tx)
	cmds := []stockMutationCommand{
		{ProductID: "p:x", WarehouseID: "w"},
		{ProductID: "p", WarehouseID: "x:w"},
	}
	if _, err := svc.batchLockStockLevels(ctx, "t1", "c1", cmds); err != nil {
		t.Fatal(err)
	}
	want := []string{`"t1":"c1":"p":"x:w":""`, `"t1":"c1":"p:x":"w":""`}
	if !reflect.DeepEqual(tx.keys, want) {
		t.Fatalf("missing stock advisory lock order = %v, want %v", tx.keys, want)
	}
	if len(port.queries) != 4 {
		t.Fatalf("missing stock rows were not rechecked after advisory locks: %d queries", len(port.queries))
	}
}

func TestStockCoreKeys(t *testing.T) {
	cmd := stockMutationCommand{
		ProductID: "p", WarehouseID: "w", ReferenceType: "sale", ReferenceID: "s", VariantID: "v", Delta: 2,
	}
	if got := cmd.key(); got != (types.StockKey{ProductID: "p", VariantID: "v", WarehouseID: "w"}) {
		t.Fatalf("key = %+v", got)
	}
	if got := stockMovementDedupKey(cmd); got != (stockMovementKey{productID: "p", warehouseID: "w", referenceType: "sale", referenceID: "s", variantID: "v"}) {
		t.Fatalf("dedup = %+v", got)
	}
	left, right := cmd, cmd
	left.WarehouseID = "w|w"
	right.ProductID = "p|w"
	if stockMovementDedupKey(left) == stockMovementDedupKey(right) {
		t.Fatal("distinct stock references collided")
	}
	level := &types.StockLevel{QuantityOnHand: 6, QuantityAvailable: 5}
	skip := idempotentStockSkipItem(cmd, level, 3.5)
	if skip["variant_id"] != "v" || skip["new_quantity"] != 6.0 || skip["idempotent_skip"] != true || skip["unit_cost"] != 3.5 {
		t.Fatalf("skip = %#v", skip)
	}
	items := atomicStockResponseItems([]map[string]any{atomicStockUpdatedItem(cmd, level, 1.25)})
	if len(items) != 1 || items[0].ProductID != "p" || items[0].VariantID != "v" || items[0].NewQuantity != 6 || items[0].QuantityChange != 2 || items[0].UnitCost != 1.25 {
		t.Fatalf("response = %+v", items)
	}
}
