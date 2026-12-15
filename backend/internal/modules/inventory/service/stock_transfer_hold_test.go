package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestCreateStockTransfer_ReservesAvailableStock(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	first, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("first draft: %v", err)
	}
	src, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: "p1", WarehouseID: "w-src"})
	if err != nil || src.QuantityAvailable != 0 {
		t.Fatalf("available after hold = %+v %v, want 0", src, err)
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 10}},
	}); err == nil {
		t.Fatal("second draft of the same 10 units must be refused")
	}
	if _, err := svc.CancelStockTransfer(ctx, types.StockTransferActionRequest{TransferID: first.TransferID}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 10}},
	}); err != nil {
		t.Fatalf("after cancel: %v", err)
	}
}

func TestCreateStockTransfer_ReservesSummedQuantity(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{
			{ProductID: "p1", Quantity: 3},
			{ProductID: "p1", Quantity: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}
	src, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: "p1", WarehouseID: "w-src"})
	if err != nil {
		t.Fatal(err)
	}
	if src.QuantityReserved != 4 || src.QuantityAvailable != 6 {
		t.Fatalf("reserved/available = %v/%v, want 4/6", src.QuantityReserved, src.QuantityAvailable)
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 7}},
	}); err == nil {
		t.Fatal("a following transfer of 7 must be refused; 4 are already held")
	}
}

// A draft transfer holds its stock until it ships, is cancelled or is deleted.
// The hold carries no expiry, so the reservation expiry job (which frees a POS
// cart's holds after minutes) never releases it under the draft.
func TestCreateStockTransfer_HoldDoesNotExpire(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	out, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	holds, _, err := repo.List(ctx, "StockReservation", map[string]any{"reference_id": out.TransferID}, 10, 0)
	if err != nil || len(holds) != 1 {
		t.Fatalf("holds = %v, %v; want the transfer's one hold", holds, err)
	}
	if expires := holds[0]["expires_at"]; expires != nil {
		t.Fatalf("the draft's hold expires at %v; want no expiry", expires)
	}
}

// A till's reserve and release cannot reach a draft transfer's hold by naming
// the transfer: the stock stays set aside until the transfer ships or is
// cancelled.
func TestTillCannotMoveATransferHold(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	out, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	hold := types.ReserveStockRequest{ProductID: "p1", WarehouseID: "w-src", Quantity: 1, ReservationID: out.TransferID}
	if _, err := svc.ReleaseStockReservation(ctx, hold); !apperr.IsForbidden(err) {
		t.Fatalf("release of the transfer's hold = %v, want forbidden", err)
	}
	if _, err := svc.ReserveStock(ctx, hold); !apperr.IsForbidden(err) {
		t.Fatalf("resizing the transfer's hold = %v, want forbidden", err)
	}
	src, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: "p1", WarehouseID: "w-src"})
	if err != nil || src.QuantityReserved != 4 {
		t.Fatalf("reserved = %+v %v, want the transfer's 4", src, err)
	}
	if _, err := svc.CancelStockTransfer(ctx, types.StockTransferActionRequest{TransferID: out.TransferID}); err != nil {
		t.Fatalf("the transfer's own cancel frees it: %v", err)
	}
}
