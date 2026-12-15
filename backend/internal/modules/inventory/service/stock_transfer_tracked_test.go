package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTransferReceiptUsesStockQuantityPrecision(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	created, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 0.3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatal(err)
	}
	lineID := conv.AsString(onlyTransferLine(t, repo, created.TransferID)["id"])
	request := types.StockTransferActionRequest{TransferID: created.TransferID,
		Items: []types.StockTransferReceiptLine{{ItemID: lineID, ReceivedQuantity: 0.12345}}}
	if _, err := svc.ReceiveStockTransfer(ctx, request); err == nil || !strings.Contains(err.Error(), "four decimal places") {
		t.Fatalf("unstorable receipt quantity accepted or not explained: %v", err)
	}
	counted := 0.1
	counted += 0.2
	request.Items[0].ReceivedQuantity = counted
	if _, err := svc.ReceiveStockTransfer(ctx, request); err != nil {
		t.Fatalf("rounded count should equal the shipment: %v", err)
	}
	if received := conv.ToFloat64(onlyTransferLine(t, repo, created.TransferID)["received_quantity"]); received != 0.3 {
		t.Fatalf("received quantity = %v, want 0.3", received)
	}
}

func seedSerials(repo *testutil.MockEntityRepository, warehouseID string, serials ...string) {
	for _, sn := range serials {
		repo.Seed("SerialNumber", map[string]any{
			"id": "id-" + sn, "tenant_id": "t1", "company_id": "c1", "product_id": "p1",
			"warehouse_id": warehouseID, "serial": sn, "status": serialAvailable,
		})
	}
}

func serialAt(t *testing.T, repo *testutil.MockEntityRepository, sn string) (status, warehouseID string) {
	t.Helper()
	row, err := repo.Get(context.Background(), "SerialNumber", "id-"+sn)
	if err != nil {
		t.Fatal(err)
	}
	return conv.AsString(row["status"]), conv.AsString(row["warehouse_id"])
}

func onlyTransferLine(t *testing.T, repo *testutil.MockEntityRepository, transferID string) map[string]any {
	t.Helper()
	rows, _, err := repo.List(context.Background(), "StockTransferItem", map[string]any{"stock_transfer_id": transferID}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("transfer lines: %v %v", rows, err)
	}
	return rows[0]
}

func TestTransferShippedMovementsDistinguishesZeroFromMissing(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	transferService := svc.(*DefaultService)
	for _, row := range []map[string]any{
		{"id": "m-zero", "reference_id": "zero", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": 0.0},
		{"id": "m-missing", "reference_id": "missing", "movement_type": "transfer_out", "product_id": "p1"},
		{"id": "m-invalid", "reference_id": "invalid", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": "bad"},
		{"id": "m-negative", "reference_id": "negative", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": -3.0},
	} {
		row["quantity"] = -1.0
		row["warehouse_id"] = "w-src"
		row["tenant_id"] = "t1"
		row["company_id"] = "c1"
		row["reference_type"] = stockTransferReferenceType
		repo.Seed("StockMovement", row)
	}
	zero, err := transferService.transferShippedMovements(ctx, "zero")
	if err != nil {
		t.Fatal(err)
	}
	if movement, recorded := zero[stockLineKey("p1", "")]; !recorded || !movement.hasCost || movement.unitCost != 0 {
		t.Fatalf("explicit zero cost was lost: %v", zero)
	}
	missing, err := transferService.transferShippedMovements(ctx, "missing")
	if movement, recorded := missing[stockLineKey("p1", "")]; err != nil || !recorded || movement.hasCost {
		t.Fatalf("missing cost was treated as recorded: %v, err=%v", missing, err)
	}
	if _, err := transferService.transferShippedMovements(ctx, "invalid"); err == nil {
		t.Fatal("malformed shipped cost was accepted")
	}
	if _, err := transferService.transferShippedMovements(ctx, "negative"); err == nil {
		t.Fatal("negative shipped cost was accepted")
	}
}

func TestTransferShippedMovementsUsesOnlyScopedTransferMovements(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	transferService := svc.(*DefaultService)
	for _, row := range []map[string]any{
		{"id": "foreign", "tenant_id": "t1", "company_id": "c2", "reference_type": stockTransferReferenceType, "reference_id": "foreign-only", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": 99.0},
		{"id": "wrong-kind", "tenant_id": "t1", "company_id": "c1", "reference_type": "other", "reference_id": "wrong-kind-only", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": 99.0},
		{"id": "dup-1", "tenant_id": "t1", "company_id": "c1", "reference_type": stockTransferReferenceType, "reference_id": "duplicate", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": 3.0},
		{"id": "dup-2", "tenant_id": "t1", "company_id": "c1", "reference_type": stockTransferReferenceType, "reference_id": "duplicate", "movement_type": "transfer_out", "product_id": "p1", "unit_cost": 7.0},
	} {
		row["quantity"] = -1.0
		row["warehouse_id"] = "w-src"
		repo.Seed("StockMovement", row)
	}
	for _, id := range []string{"foreign-only", "wrong-kind-only"} {
		costs, err := transferService.transferShippedMovements(ctx, id)
		if err != nil || len(costs) != 0 {
			t.Fatalf("%s included unrelated movements: costs=%v, err=%v", id, costs, err)
		}
	}
	if _, err := transferService.transferShippedMovements(ctx, "duplicate"); err == nil {
		t.Fatal("duplicate shipped cost was accepted")
	}
}

func TestStockTransferCancellationRestoresShippedCost(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ShipStockTransfer(ctx, types.StockTransferActionRequest{TransferID: "st-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 10.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelStockTransfer(ctx, types.StockTransferActionRequest{TransferID: "st-1"}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "st-1", "movement_type": "transfer_rollback"}, 10, 0)
	if err != nil || len(rows) != 1 || conv.ToFloat64(rows[0]["unit_cost"]) != 4 {
		t.Fatalf("rollback did not retain shipped cost: rows=%v, err=%v", rows, err)
	}
	product, err := repo.Get(ctx, "Product", "p1")
	if err != nil || conv.ToFloat64(product["cost_price"]) != 7.6 {
		t.Fatalf("rollback cost basis = %v, err=%v; want 7.6", product, err)
	}
}

func TestStockTransferPreservesZeroShippedCost(t *testing.T) {
	for _, target := range []string{"receive", "cancel"} {
		t.Run(target, func(t *testing.T) {
			svc, repo, ctx := transferTestService(t)
			if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 0.0}); err != nil {
				t.Fatal(err)
			}
			req := types.StockTransferActionRequest{TransferID: "st-1"}
			if _, err := svc.ShipStockTransfer(ctx, req); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 10.0}); err != nil {
				t.Fatal(err)
			}
			movementType := "transfer_in"
			var err error
			if target == "receive" {
				_, err = svc.ReceiveStockTransfer(ctx, req)
			} else {
				movementType = "transfer_rollback"
				_, err = svc.CancelStockTransfer(ctx, req)
			}
			if err != nil {
				t.Fatal(err)
			}
			rows, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "st-1", "movement_type": movementType}, 10, 0)
			if err != nil || len(rows) != 1 {
				t.Fatalf("settlement movement: %v, err=%v", rows, err)
			}
			if cost, recorded := rows[0]["unit_cost"]; !recorded || conv.ToFloat64(cost) != 0 {
				t.Fatalf("zero shipped cost was lost: %v", rows[0])
			}
			product, err := repo.Get(ctx, "Product", "p1")
			if err != nil || conv.ToFloat64(product["cost_price"]) != 6 {
				t.Fatalf("settlement cost basis = %v, err=%v; want 6", product, err)
			}
		})
	}
}

// A serial-tracked transfer names one available serial per unit; shipping puts
// them in transit, a short receipt names the ones that arrived and writes the
// rest off.
func TestStockTransfer_SerialTrackedShortReceipt(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true, "name": "Phone"}); err != nil {
		t.Fatal(err)
	}
	seedSerials(repo, "w-src", "S-1", "S-2", "S-3")
	seedSerials(repo, "w-dst", "S-9")

	line := func(serials ...string) types.CreateStockTransferRequest {
		return types.CreateStockTransferRequest{FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
			Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 3, SerialNumbers: serials}}}
	}
	if _, err := svc.CreateStockTransfer(ctx, line("S-1", "S-2")); err == nil {
		t.Fatal("a line must name one serial per unit")
	}
	if _, err := svc.CreateStockTransfer(ctx, line("S-1", "S-2", "S-9")); err == nil {
		t.Fatal("a serial in another warehouse must be refused")
	}
	created, err := svc.CreateStockTransfer(ctx, line("S-1", "S-2", "S-3"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatalf("ship: %v", err)
	}
	for _, sn := range []string{"S-1", "S-2", "S-3"} {
		if status, _ := serialAt(t, repo, sn); status != serialInTransit {
			t.Fatalf("%s after ship: %s, want in_transit", sn, status)
		}
	}

	itemID := conv.AsString(onlyTransferLine(t, repo, created.TransferID)["id"])
	receipt := func(serials ...string) types.StockTransferActionRequest {
		return types.StockTransferActionRequest{TransferID: created.TransferID,
			Items: []types.StockTransferReceiptLine{{ItemID: itemID, ReceivedQuantity: 2, SerialNumbers: serials}}}
	}
	if _, err := svc.ReceiveStockTransfer(ctx, receipt()); err == nil {
		t.Fatal("a short receipt of a serial-tracked line must name the serials that arrived")
	}
	if _, err := svc.ReceiveStockTransfer(ctx, receipt("S-1", "S-9")); err == nil {
		t.Fatal("a serial that was not shipped must be refused")
	}
	if _, err := svc.ReceiveStockTransfer(ctx, receipt("S-1", "S-3")); err != nil {
		t.Fatalf("receive: %v", err)
	}
	for sn, want := range map[string][2]string{
		"S-1": {serialAvailable, "w-dst"}, "S-3": {serialAvailable, "w-dst"}, "S-2": {serialWrittenOff, "w-dst"},
	} {
		if status, wh := serialAt(t, repo, sn); status != want[0] || wh != want[1] {
			t.Fatalf("%s after receipt: %s in %s, want %s in %s", sn, status, wh, want[0], want[1])
		}
	}
	if got := onHand(t, repo, "sl-dst"); got != 2 {
		t.Fatalf("destination on-hand = %v, want 2", got)
	}
}

// Cancelling an in-transit transfer makes its serials available in the source.
func TestStockTransfer_SerialTrackedCancelReturnsSerials(t *testing.T) {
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
	if status, wh := serialAt(t, repo, "S-1"); status != serialAvailable || wh != "w-src" {
		t.Fatalf("S-1 after cancel: %s in %s", status, wh)
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("source on-hand = %v, want 10", got)
	}
}

// A batch-tracked transfer names a batch that holds the quantity; units lost
// in transit leave the batch.
func TestStockTransfer_BatchTracked(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_batches": true}); err != nil {
		t.Fatal(err)
	}
	repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1",
		"batch_number": "B-1", "quantity": 4.0, "status": batchActive})
	req := func(batch string, qty float64) types.CreateStockTransferRequest {
		return types.CreateStockTransferRequest{FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
			Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: qty, BatchNumber: batch}}}
	}
	if _, err := svc.CreateStockTransfer(ctx, req("", 3)); err == nil {
		t.Fatal("a batch-tracked line must name its batch")
	}
	if _, err := svc.CreateStockTransfer(ctx, req("B-1", 5)); err == nil {
		t.Fatal("a batch cannot supply more than it holds")
	}
	created, err := svc.CreateStockTransfer(ctx, req("B-1", 3))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	line := onlyTransferLine(t, repo, created.TransferID)
	if conv.AsString(line["batch_id"]) != "b1" {
		t.Fatalf("line batch_id = %v, want b1", line["batch_id"])
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if _, err := svc.ReceiveStockTransfer(ctx, types.StockTransferActionRequest{TransferID: created.TransferID,
		Items: []types.StockTransferReceiptLine{{ItemID: conv.AsString(line["id"]), ReceivedQuantity: 2}}}); err != nil {
		t.Fatalf("receive: %v", err)
	}
	batch, err := repo.Get(ctx, "Batch", "b1")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.ToFloat64(batch["quantity"]); got != 3 {
		t.Fatalf("batch quantity = %v, want 3 (one unit lost in transit)", got)
	}
}

func TestStockTransfer_CombinedBatchQuantity(t *testing.T) {
	request := types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{
			{ProductID: "p1", Quantity: 3, BatchNumber: "B-1"},
			{ProductID: "p1", Quantity: 2, BatchNumber: "B-1"},
		},
	}
	t.Run("create", func(t *testing.T) {
		svc, repo, ctx := transferTestService(t)
		if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_batches": true}); err != nil {
			t.Fatal(err)
		}
		repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "batch_number": "B-1", "quantity": 4.0, "status": batchActive})
		if _, err := svc.CreateStockTransfer(ctx, request); err == nil {
			t.Fatal("combined lines exceeded batch availability")
		}
	})
	t.Run("within batch", func(t *testing.T) {
		svc, repo, ctx := transferTestService(t)
		if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_batches": true}); err != nil {
			t.Fatal(err)
		}
		repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "batch_number": "B-1", "quantity": 4.0, "status": batchActive})
		allowed := request
		allowed.Items = append([]types.CreateStockTransferLine(nil), request.Items...)
		allowed.Items[1].Quantity = 1
		created, err := svc.CreateStockTransfer(ctx, allowed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("ship", func(t *testing.T) {
		svc, repo, ctx := transferTestService(t)
		if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_batches": true}); err != nil {
			t.Fatal(err)
		}
		repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "batch_number": "B-1", "quantity": 6.0, "status": batchActive})
		created, err := svc.CreateStockTransfer(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Update(ctx, "Batch", "b1", map[string]any{"quantity": 4.0}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ShipStockTransfer(ctx, transfer(created.TransferID)); err == nil {
			t.Fatal("shipment exceeded current batch availability")
		}
		if got := onHand(t, repo, "sl-src"); got != 10 {
			t.Fatalf("rejected shipment changed source stock to %v", got)
		}
	})
}
