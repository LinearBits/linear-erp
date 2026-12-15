package service

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func movementSerials(t *testing.T, repo *testutil.MockEntityRepository, filters map[string]any) string {
	t.Helper()
	rows, _, err := repo.List(context.Background(), "StockMovement", filters, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("movements %v: %v, err=%v", filters, rows, err)
	}
	// Lines of one item merge in the order the store lists them: the set matters, not the order.
	serials := strings.Split(conv.AsString(rows[0]["serial_number"]), ", ")
	slices.Sort(serials)
	return strings.Join(serials, ", ")
}

// A serial's history is read from the movements that name it: an adjustment
// and each leg of a transfer record the serials they carried.
func TestAdjustmentMovementRecordsItsSerials(t *testing.T) {
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	ctx := adjustmentCtx("u1")
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true}); err != nil {
		t.Fatal(err)
	}
	seedSerials(repo, "w1", "S-4", "S-5")
	if _, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ID: "adj-1", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "damaged", Quantity: 2, SerialNumbers: []string{" S-5 ", "S-4"},
	}); err != nil {
		t.Fatalf("write-off: %v", err)
	}
	if got := movementSerials(t, repo, map[string]any{"reference_id": "adj-1"}); got != "S-4, S-5" {
		t.Fatalf("adjustment movement serials = %q, want S-4 and S-5", got)
	}
}

func TestTransferMovementsRecordTheSerialsTheyCarry(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true}); err != nil {
		t.Fatal(err)
	}
	seedSerials(repo, "w-src", "S-1", "S-2", "S-3")

	created, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{
			{ProductID: "p1", Quantity: 2, SerialNumbers: []string{"S-1", "S-2"}},
			{ProductID: "p1", Quantity: 1, SerialNumbers: []string{"S-3"}},
		}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatalf("ship: %v", err)
	}
	shipped := map[string]any{"reference_id": created.TransferID, "movement_type": "transfer_out"}
	if got := movementSerials(t, repo, shipped); got != "S-1, S-2, S-3" {
		t.Fatalf("shipped movement serials = %q, want S-1, S-2, S-3", got)
	}

	lines, _, err := repo.List(ctx, "StockTransferItem", map[string]any{"stock_transfer_id": created.TransferID}, 10, 0)
	if err != nil || len(lines) != 2 {
		t.Fatalf("transfer lines: %v %v", lines, err)
	}
	var receipt []types.StockTransferReceiptLine
	for _, line := range lines {
		if conv.ToFloat64(line["quantity"]) == 2 {
			receipt = append(receipt, types.StockTransferReceiptLine{ItemID: conv.AsString(line["id"]), ReceivedQuantity: 1, SerialNumbers: []string{"S-2"}})
		}
	}
	if _, err := svc.ReceiveStockTransfer(ctx, types.StockTransferActionRequest{TransferID: created.TransferID, Items: receipt}); err != nil {
		t.Fatalf("receive: %v", err)
	}
	arrived := map[string]any{"reference_id": created.TransferID, "movement_type": "transfer_in"}
	if got := movementSerials(t, repo, arrived); got != "S-2, S-3" && got != "S-3, S-2" {
		t.Fatalf("received movement serials = %q, want S-2 and S-3 (S-1 was lost)", got)
	}
}

func TestCancelledTransferMovementRecordsTheReturnedSerials(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true}); err != nil {
		t.Fatal(err)
	}
	seedSerials(repo, "w-src", "S-1")
	created, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 1, SerialNumbers: []string{"S-1"}}}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if _, err := svc.CancelStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	returned := map[string]any{"reference_id": created.TransferID, "movement_type": "transfer_rollback"}
	if got := movementSerials(t, repo, returned); got != "S-1" {
		t.Fatalf("rollback movement serials = %q, want S-1", got)
	}
}

// Lines merged into one movement carry every line's serials, and merging
// leaves the caller's lines as they were.
func TestMergeStockMutationCommandsKeepsEverySerial(t *testing.T) {
	first := make([]string, 1, 4)
	first[0] = "S-1"
	cmds := []stockMutationCommand{
		{ProductID: "p1", WarehouseID: "w1", Delta: -1, ReferenceID: "tr1", SerialNumbers: first},
		{ProductID: "p1", WarehouseID: "w1", Delta: -2, ReferenceID: "tr1", SerialNumbers: []string{"S-2", "S-3"}},
		{ProductID: "p2", WarehouseID: "w1", Delta: -1, ReferenceID: "tr1"},
	}
	got, err := mergeStockMutationCommands(cmds)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !reflect.DeepEqual(got[0].SerialNumbers, []string{"S-1", "S-2", "S-3"}) || len(got[1].SerialNumbers) != 0 {
		t.Fatalf("merged serials = %+v", got)
	}
	if spare := first[:2]; spare[1] != "" {
		t.Fatalf("merging wrote into the caller's serials: %v", spare)
	}
	if m := newStockMovement("t1", "c1", got[0], time.Now()); m.SerialNumber != "S-1, S-2, S-3" {
		t.Fatalf("movement serial_number = %q", m.SerialNumber)
	}
}

// Lines of the same item are added up before the stock check. Their sum is
// kept at the 4 decimals stock is held in, so 0.1 + 0.2 fits the 0.3 on hand.
func TestTransferLinesOfOneItemAddUpWithoutFloatDrift(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "StockLevel", "sl-src", map[string]any{"quantity_on_hand": 0.3, "quantity_available": 0.3}); err != nil {
		t.Fatal(err)
	}
	lines := func(quantities ...float64) []types.CreateStockTransferLine {
		out := make([]types.CreateStockTransferLine, 0, len(quantities))
		for _, q := range quantities {
			out = append(out, types.CreateStockTransferLine{ProductID: "p1", Quantity: q})
		}
		return out
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst", Items: lines(0.1, 0.2),
	}); err != nil {
		t.Fatalf("0.1 + 0.2 of 0.3 on hand: %v", err)
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst", Items: lines(0.1, 0.2001),
	}); err == nil {
		t.Fatal("0.3001 of 0.3 on hand must be refused")
	}
}
