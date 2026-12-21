package service

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func TestNewStockMovement(t *testing.T) {
	t.Parallel()
	movedAt := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	cmd := stockMutationCommand{
		ProductID: "p1", WarehouseID: "w1", Delta: 5, UnitCost: 2,
		MovementType: "goods_receipt", Reason: "restock",
	}
	m := newStockMovement("t1", "c1", cmd, movedAt)
	if m.TenantID != "t1" || m.ProductID != "p1" || m.Quantity != 5 {
		t.Fatalf("unexpected movement: %+v", m)
	}
	if m.UnitCost != 2 || m.TotalValue != 10 {
		t.Fatalf("cost fields: unit=%v total=%v", m.UnitCost, m.TotalValue)
	}
}

func TestIsStockMovementUniqueViolation(t *testing.T) {
	t.Parallel()
	err := &pgconn.PgError{Code: "23505", ConstraintName: "idx_stock_movements_reference_idempotent"}
	if !isStockMovementUniqueViolation(err) {
		t.Fatal("expected unique violation match")
	}
	if isStockMovementUniqueViolation(errors.New("other")) {
		t.Fatal("expected false for generic error")
	}
}

type recordingCostBasisTx struct {
	pgx.Tx
	keys []string
}

func (tx *recordingCostBasisTx) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	for _, query := range batch.QueuedQueries {
		tx.keys = append(tx.keys, query.Arguments[0].(string))
	}
	return lockedResults{}
}

type lockedResults struct{ pgx.BatchResults }

func (lockedResults) Exec() (pgconn.CommandTag, error) { return pgconn.NewCommandTag("SELECT 1"), nil }
func (lockedResults) Close() error                     { return nil }

func TestLockStockCostBasesUsesStableUniqueOrder(t *testing.T) {
	tx := &recordingCostBasisTx{}
	ctx := db.ContextWithTx(context.Background(), tx)
	err := lockStockCostBases(ctx, "tenant", []stockMutationCommand{
		{ProductID: "p2", VariantID: "v2"},
		{ProductID: "p1", VariantID: "v1"},
		{ProductID: "p1", VariantID: "v1"},
		{ProductID: "p2", VariantID: "v1"},
		{ProductID: "p1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tenant:p1:", "tenant:p1:v1", "tenant:p2:v1", "tenant:p2:v2"}
	if !reflect.DeepEqual(tx.keys, want) {
		t.Fatalf("cost basis lock order = %v, want %v", tx.keys, want)
	}
}

func TestStockMutationCommands(t *testing.T) {
	t.Parallel()
	req := func(item types.StockUpdateItem) types.AtomicStockUpdateRequest {
		return types.AtomicStockUpdateRequest{MovementType: "sale", Reason: "pos", ReferenceID: "INV-1", Items: []types.StockUpdateItem{item}}
	}
	tests := []struct {
		name    string
		item    types.StockUpdateItem
		wantErr bool
		delta   float64
		refType string
		refID   string
	}{
		{"missing ids", types.StockUpdateItem{ProductID: "p1"}, true, 0, "", ""},
		{"request reference is the default", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: -5}, false, -5, "sale", "INV-1"},
		{"own reference wins", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, ReferenceType: "invoice", ReferenceID: "i9"}, false, 1, "invoice", "i9"},
		{"subprecision movement", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 0.00001}, true, 0, "", ""},
		{"negative unit cost", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: -1}, true, 0, "", ""},
		{"nonfinite unit cost", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: math.NaN()}, true, 0, "", ""},
		{"unit cost exceeds column precision", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: 1e15}, true, 0, "", ""},
		{"inbound cost exceeds product precision", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: 1e10, MovementType: "goods_receipt"}, true, 0, "", ""},
		{"outbound cost fits movement precision", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: -1, UnitCost: 1e10}, false, -1, "sale", "INV-1"},
		{"unit cost exceeds column scale", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: 0.00001}, true, 0, "", ""},
		{"four-decimal unit cost", types.StockUpdateItem{ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: 1.2345}, false, 1, "sale", "INV-1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmds, err := stockMutationCommands(req(tc.item))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			cmd := cmds[0]
			if cmd.Delta != tc.delta || cmd.ReferenceType != tc.refType || cmd.ReferenceID != tc.refID {
				t.Fatalf("cmd=%+v", cmd)
			}
		})
	}
}

func TestStockMutationCommands_RequiresReference(t *testing.T) {
	t.Parallel()
	_, err := stockMutationCommands(types.AtomicStockUpdateRequest{
		MovementType: "sale",
		Items:        []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: -1}},
	})
	if err == nil {
		t.Fatal("expected reference_id required")
	}
}

// Lines of one document that share a movement key become one movement (the
// idempotency index allows one per key); an inbound line keeps the
// quantity-weighted cost of its parts.
func TestMergeStockMutationCommands(t *testing.T) {
	t.Parallel()
	cmds := []stockMutationCommand{
		{ProductID: "p1", WarehouseID: "w1", Delta: 2, UnitCost: 10, ReferenceType: "goods_receipt", ReferenceID: "gr1"},
		{ProductID: "p2", WarehouseID: "w1", Delta: 1, ReferenceType: "goods_receipt", ReferenceID: "gr1"},
		{ProductID: "p1", WarehouseID: "w1", Delta: 6, UnitCost: 14, ReferenceType: "goods_receipt", ReferenceID: "gr1"},
		{ProductID: "p3", WarehouseID: "w1", Delta: 1},
		{ProductID: "p3", WarehouseID: "w1", Delta: 1},
		{ProductID: "p4", WarehouseID: "w1", Delta: 2, ReferenceID: "x"},
		{ProductID: "p4", WarehouseID: "w1", Delta: -2, ReferenceID: "x"},
	}
	got, err := mergeStockMutationCommands(cmds)
	if err != nil {
		t.Fatalf("mergeStockMutationCommands: %v", err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d commands: %+v", len(got), got)
	}
	if got[0].ProductID != "p1" || got[0].Delta != 8 || got[0].UnitCost != 13 {
		t.Fatalf("merged p1 = %+v, want delta 8 at 13", got[0])
	}
	if got[2].ProductID != "p3" || got[3].ProductID != "p3" {
		t.Fatalf("unreferenced lines must stay separate: %+v", got)
	}
}

func TestMergeStockMutationCommandsRejectsCostValueDrift(t *testing.T) {
	cmds := []stockMutationCommand{
		{ProductID: "p1", WarehouseID: "w1", Delta: 60000, UnitCost: 3, MovementType: "goods_receipt", ReferenceID: "gr1"},
		{ProductID: "p1", WarehouseID: "w1", Delta: 50000, UnitCost: 5, MovementType: "goods_receipt", ReferenceID: "gr1"},
	}
	if _, err := mergeStockMutationCommands(cmds); err == nil {
		t.Fatal("merged unit cost would overstate the stock value by one unit")
	}
}

func TestMergeStockMutationCommandsZeroCostMeaning(t *testing.T) {
	for _, tc := range []struct {
		movementType string
		wantCost     float64
	}{
		{movementType: "goods_receipt", wantCost: 5},
		{movementType: "return_restock", wantCost: 10},
	} {
		t.Run(tc.movementType, func(t *testing.T) {
			cmds := []stockMutationCommand{
				{ProductID: "p1", WarehouseID: "w1", Delta: 5, MovementType: tc.movementType, ReferenceType: tc.movementType, ReferenceID: "ref1"},
				{ProductID: "p1", WarehouseID: "w1", Delta: 5, UnitCost: 10, MovementType: tc.movementType, ReferenceType: tc.movementType, ReferenceID: "ref1"},
			}
			merged, err := mergeStockMutationCommands(cmds)
			if err != nil || len(merged) != 1 || merged[0].UnitCost != tc.wantCost {
				t.Fatalf("merged commands = %+v, %v; want unit cost %v", merged, err, tc.wantCost)
			}
		})
	}
}

func TestMergeStockMutationCommandsRejectsConflictingDetails(t *testing.T) {
	base := stockMutationCommand{ProductID: "p1", WarehouseID: "w1", Delta: -1, MovementType: "sale", ReferenceType: "order", ReferenceID: "o1", ReservationRef: "hold-a"}
	for _, tc := range []struct {
		name   string
		change func(*stockMutationCommand)
	}{
		{name: "movement type", change: func(cmd *stockMutationCommand) { cmd.MovementType = "adjustment" }},
		{name: "reservation", change: func(cmd *stockMutationCommand) { cmd.ReservationRef = "hold-b" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := base
			tc.change(&next)
			if _, err := mergeStockMutationCommands([]stockMutationCommand{base, next}); err == nil {
				t.Fatal("expected conflicting stock lines to be rejected")
			}
		})
	}
}

func TestMergeStockMutationCommandsRejectsQuantityOverflow(t *testing.T) {
	cmd := stockMutationCommand{ProductID: "p1", WarehouseID: "w1", Delta: 600_000_000_000_000, ReferenceType: "adjustment", ReferenceID: "a1"}
	if _, err := mergeStockMutationCommands([]stockMutationCommand{cmd, cmd}); err == nil {
		t.Fatal("merged quantity exceeding numeric(19,4) was accepted")
	}
}

func TestMovementBlendsCost(t *testing.T) {
	for mt, want := range map[string]bool{
		"goods_receipt": true, "return_restock": true, "void_reversal": true, "transfer_in": true,
		"transfer_rollback": true, "adjustment": false, "sale": false, "transfer_out": false,
		"purchase_receipt": false, "in": false,
	} {
		if got := movementBlendsCost(mt); got != want {
			t.Fatalf("movementBlendsCost(%q) = %v, want %v", mt, got, want)
		}
	}
}

// An acquisition or a restock records the cost it carries, and so does an
// issue its caller costed (so its journal and a later reversal use that
// cost). A line without a cost is stamped with the average by
// AtomicStockUpdate.
func TestNewStockMovement_UnitCost(t *testing.T) {
	cases := []struct {
		movementType string
		delta, cost  float64
		want         float64
	}{
		{"goods_receipt", 3, 4.5, 4.5},
		{"sale", -3, 4.5, 4.5},
		{"sale", -3, 0, 0},
		{"return_restock", 3, 4.5, 4.5},
		{"adjustment", 3, 4.5, 0},
	}
	for _, c := range cases {
		m := newStockMovement("t1", "c1", stockMutationCommand{ProductID: "p1", WarehouseID: "w1", Delta: c.delta, UnitCost: c.cost, MovementType: c.movementType}, time.Now())
		if m.UnitCost != c.want || m.TotalValue != c.want*c.delta {
			t.Fatalf("%s %v@%v: unit cost = %v total %v, want %v", c.movementType, c.delta, c.cost, m.UnitCost, m.TotalValue, c.want)
		}
	}
}
