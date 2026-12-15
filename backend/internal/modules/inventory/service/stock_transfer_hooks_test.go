package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type rejectRollbackMovementRepo struct {
	*testutil.MockEntityRepository
}

func (r *rejectRollbackMovementRepo) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if strings.EqualFold(entity, "StockMovement") && conv.AsString(payload["movement_type"]) == "transfer_rollback" {
		return nil, errors.New("rollback movement rejected")
	}
	return r.MockEntityRepository.Create(ctx, entity, payload)
}

func TestStockTransferCancelRetainsStatusWhenRollbackMovementFails(t *testing.T) {
	shipService, repo, ctx := transferTestService(t)
	req := types.StockTransferActionRequest{TransferID: "st-1"}
	if _, err := shipService.ShipStockTransfer(ctx, req); err != nil {
		t.Fatal(err)
	}
	cancelService := NewService(inventoryTestDepsWith(
		crud.NewCRUDPort(&rejectRollbackMovementRepo{repo}), events.NewBus(), &stubInventoryTxManager{},
	))
	if _, err := cancelService.CancelStockTransfer(ctx, req); err == nil {
		t.Fatal("cancel succeeded despite a failed rollback movement")
	}
	transfer, err := repo.Get(ctx, "StockTransfer", "st-1")
	if err != nil || conv.AsString(transfer["status"]) != "in_transit" {
		t.Fatalf("transfer status changed after rollback failure: transfer=%v, err=%v", transfer, err)
	}
}

func transferTestService(t *testing.T) (Service, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := companyRepo()
	for _, w := range []string{"w-src", "w-dst"} {
		mockRepo.Seed("Warehouse", map[string]any{"id": w, "tenant_id": "t1", "company_id": "c1", "name": w})
	}
	mockRepo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 0.0})
	mockRepo.Seed("StockLevel", map[string]any{
		"id": "sl-src", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-src",
		"quantity_on_hand": 10.0, "quantity_available": 10.0,
	})
	mockRepo.Seed("StockLevel", map[string]any{
		"id": "sl-dst", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-dst",
		"quantity_on_hand": 0.0, "quantity_available": 0.0,
	})
	mockRepo.Seed("StockTransfer", map[string]any{
		"id": "st-1", "tenant_id": "t1", "company_id": "c1",
		"status": "draft", "from_warehouse_id": "w-src", "to_warehouse_id": "w-dst",
	})
	// Two lines for the same product are moved together.
	mockRepo.Seed("StockTransferItem", map[string]any{
		"id": "sti-1", "tenant_id": "t1", "company_id": "c1",
		"stock_transfer_id": "st-1", "product_id": "p1", "quantity": 3.0,
	})
	mockRepo.Seed("StockTransferItem", map[string]any{
		"id": "sti-2", "tenant_id": "t1", "company_id": "c1",
		"stock_transfer_id": "st-1", "product_id": "p1", "quantity": 1.0,
	})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mockRepo), events.NewBus(), &stubInventoryTxManager{}))
	numbers := 0
	svc.(*DefaultService).docNumber = func(_ context.Context, _, _, _, prefix string) (string, error) {
		numbers++
		return fmt.Sprintf("%s-%06d", prefix, numbers), nil
	}
	return svc, mockRepo, ctx
}

func onHand(t *testing.T, repo *testutil.MockEntityRepository, id string) float64 {
	t.Helper()
	row, err := repo.Get(context.Background(), "StockLevel", id)
	if err != nil {
		t.Fatal(err)
	}
	return conv.ToFloat64(row["quantity_on_hand"])
}

func transfer(id string) types.StockTransferActionRequest {
	return types.StockTransferActionRequest{TransferID: id}
}

// Shipping takes the lines out of the source warehouse, receiving puts them
// into the destination; each exactly once. A status edit cannot move stock.
func TestStockTransfer_ShipThenReceiveMovesStockOnce(t *testing.T) {
	svc, repo, ctx := transferTestService(t)

	if _, err := svc.StockTransfers().Update(ctx, "st-1", map[string]any{"status": "in_transit"}); err == nil {
		t.Fatal("a status edit must not ship a transfer")
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 6 {
		t.Fatalf("source on-hand after ship = %v, want 6", got)
	}
	if got := onHand(t, repo, "sl-dst"); got != 0 {
		t.Fatalf("destination on-hand after ship = %v, want 0", got)
	}
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-1")); err == nil {
		t.Fatal("a shipped transfer must not ship again")
	}

	if _, err := svc.ReceiveStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("receive: %v", err)
	}
	if got := onHand(t, repo, "sl-dst"); got != 4 {
		t.Fatalf("destination on-hand after receive = %v, want 4", got)
	}
	if _, err := svc.ReceiveStockTransfer(ctx, transfer("st-1")); err == nil {
		t.Fatal("a received transfer must not be received again")
	}
	if _, err := svc.CancelStockTransfer(ctx, transfer("st-1")); err == nil {
		t.Fatal("a received transfer must not be cancelled")
	}
	if onHand(t, repo, "sl-src") != 6 || onHand(t, repo, "sl-dst") != 4 {
		t.Fatalf("stock moved again: src=%v dst=%v", onHand(t, repo, "sl-src"), onHand(t, repo, "sl-dst"))
	}

	movements, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "st-1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]bool{}
	for _, m := range movements {
		types[conv.AsString(m["movement_type"])] = true
	}
	if !types["transfer_out"] || !types["transfer_in"] {
		t.Fatalf("expected transfer_out and transfer_in movements, got %v", types)
	}
}

func TestStockTransfer_ReceiveRequiresShipment(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.ReceiveStockTransfer(ctx, transfer("st-1")); err == nil {
		t.Fatal("a draft transfer must not be received")
	}
	if onHand(t, repo, "sl-src") != 10 || onHand(t, repo, "sl-dst") != 0 {
		t.Fatal("rejected receive moved stock")
	}
}

func TestStockTransfer_CancelInTransitReturnsStock(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if _, err := svc.StockTransfers().Update(ctx, "st-1", map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("a status edit must not cancel a transfer in transit")
	}
	if _, err := svc.CancelStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("source on-hand after cancel = %v, want 10", got)
	}
	if _, err := svc.ReceiveStockTransfer(ctx, transfer("st-1")); err == nil {
		t.Fatal("a cancelled transfer must not be received")
	}
}

func TestStockTransfer_CancelledShipmentCannotBeDeleted(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if _, err := svc.CancelStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := svc.StockTransfers().Delete(ctx, "st-1"); !apperr.IsBadRequest(err) {
		t.Fatalf("delete shipped transfer: got %v, want validation error", err)
	}
	if row, err := repo.Get(ctx, "StockTransfer", "st-1"); err != nil || row == nil {
		t.Fatalf("cancelled transfer lost its audit record: row=%v err=%v", row, err)
	}
}

func TestStockTransfer_CancelledDraftCanBeDeleted(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.CancelStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("cancel draft: %v", err)
	}
	if err := svc.StockTransfers().Delete(ctx, "st-1"); err != nil {
		t.Fatalf("delete cancelled draft: %v", err)
	}
	if row, err := repo.Get(ctx, "StockTransfer", "st-1"); row != nil || !apperr.IsNotFound(err) {
		t.Fatalf("cancelled draft remains: row=%v err=%v", row, err)
	}
}

func TestStockTransfer_StatusEditCannotCancelDraft(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.StockTransfers().Update(ctx, "st-1", map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("a status edit must not cancel a draft transfer")
	}
	row, err := crud.NewCRUDPort(repo).Get(ctx, "StockTransfer", "st-1")
	if err != nil || row["status"] != "draft" {
		t.Fatalf("stored = %#v err=%v", row, err)
	}
	if _, err := svc.StockTransfers().Update(ctx, "st-1", map[string]any{"status": "", "notes": "packed"}); err != nil {
		t.Fatal(err)
	}
	row, err = crud.NewCRUDPort(repo).Get(ctx, "StockTransfer", "st-1")
	if err != nil || row["status"] != "draft" || row["notes"] != "packed" {
		t.Fatalf("status-only update changed server status: %#v err=%v", row, err)
	}
}

func TestStockTransfer_DraftWarehousesStayWithReservation(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.Seed("Warehouse", map[string]any{"id": "w-other", "tenant_id": "t1", "company_id": "c1", "name": "other"})
	out, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"from_warehouse_id", "to_warehouse_id"} {
		if _, err := svc.StockTransfers().Update(ctx, out.TransferID, map[string]any{field: "w-other"}); err == nil {
			t.Errorf("draft %s changed without moving its reservation", field)
		}
	}
	if _, err := svc.StockTransfers().Update(ctx, out.TransferID, map[string]any{"notes": "packed"}); err != nil {
		t.Fatalf("draft notes update: %v", err)
	}
}

func TestStockTransfer_CancelDraftMovesNothing(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.CancelStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if onHand(t, repo, "sl-src") != 10 {
		t.Fatal("cancelling a draft moved stock")
	}
}

func TestStockTransfer_RejectsForeignWarehouse(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.Seed("Warehouse", map[string]any{"id": "w-other", "tenant_id": "t1", "company_id": "c2", "name": "other"})
	repo.Seed("StockTransfer", map[string]any{
		"id": "st-x", "tenant_id": "t1", "company_id": "c1",
		"status": "draft", "from_warehouse_id": "w-other", "to_warehouse_id": "w-dst",
	})
	repo.Seed("StockTransferItem", map[string]any{
		"id": "sti-x", "tenant_id": "t1", "company_id": "c1",
		"stock_transfer_id": "st-x", "product_id": "p1", "quantity": 1.0,
	})
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-x")); err == nil {
		t.Fatal("shipping from another company's warehouse must be refused")
	}
}

func TestStockTransfer_GenericCreateRefused(t *testing.T) {
	if err := stockTransferBeforeCreateHook(context.Background(), map[string]any{"status": "draft"}); err == nil {
		t.Fatal("transfers are created with createStockTransfer")
	}
}

// createStockTransfer records the header and lines, refusing more than the
// source has available; receive_now ships and receives in one go.
func TestStockTransfer_CreateChecksAvailabilityAndQuickTransfers(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 7}, {ProductID: "p1", Quantity: 4}},
	}); err == nil {
		t.Fatal("11 requested of 10 available must be refused")
	}
	out, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst", ReceiveNow: true,
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 3}},
	})
	if err != nil {
		t.Fatalf("quick transfer: %v", err)
	}
	if out.Status != "received" || onHand(t, repo, "sl-src") != 7 || onHand(t, repo, "sl-dst") != 3 {
		t.Fatalf("status=%s src=%v dst=%v", out.Status, onHand(t, repo, "sl-src"), onHand(t, repo, "sl-dst"))
	}
}

// Once shipped, the warehouses cannot be changed (cancel would return the
// stock to a warehouse it never left). A short receipt receives what arrived.
func TestStockTransfer_ShippedTransferIsFrozenAndShortReceipt(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.ShipStockTransfer(ctx, transfer("st-1")); err != nil {
		t.Fatalf("ship: %v", err)
	}
	if _, err := svc.StockTransfers().Update(ctx, "st-1", map[string]any{"from_warehouse_id": "w-dst"}); err == nil {
		t.Fatal("changing the source warehouse of a shipped transfer must be rejected")
	}
	over := types.StockTransferActionRequest{TransferID: "st-1", Items: []types.StockTransferReceiptLine{{ItemID: "sti-1", ReceivedQuantity: 9}}}
	if _, err := svc.ReceiveStockTransfer(ctx, over); err == nil {
		t.Fatal("receiving more than was shipped must be refused")
	}
	short := types.StockTransferActionRequest{TransferID: "st-1", Items: []types.StockTransferReceiptLine{{ItemID: "sti-1", ReceivedQuantity: 2}}}
	if _, err := svc.ReceiveStockTransfer(ctx, short); err != nil {
		t.Fatalf("receive: %v", err)
	}
	// sti-1: 2 of 3 arrived; sti-2: 1 of 1.
	if got := onHand(t, repo, "sl-dst"); got != 3 {
		t.Fatalf("destination on-hand = %v, want 3", got)
	}
}

// An update hook must not inspect another tenant's transfer by id alone.
func TestStockTransferBeforeUpdateHook_ScopesByTenantAndCompany(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := companyRepo()
	mockRepo.Seed("StockTransfer", map[string]any{
		"id": "st-foreign", "tenant_id": "t2", "company_id": "c2",
		"status": "in_transit", "from_warehouse_id": "w-src", "to_warehouse_id": "w-dst",
	})
	hook := stockTransferBeforeUpdateHook(crud.NewCRUDPort(mockRepo))
	if err := hook(ctx, "st-foreign", map[string]any{"from_warehouse_id": "w-other"}); err != nil {
		t.Fatalf("a transfer outside the caller's tenant/company must look missing: %v", err)
	}
}

// A generic edit of a recorded transfer or count changes its notes, never
// the number, date or who counted that its movements and reports name.
func TestDocumentUpdateHooksKeepTheIdentifyingFields(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := companyRepo()
	mockRepo.Seed("StockTransfer", map[string]any{
		"id": "st-1", "tenant_id": "t1", "company_id": "c1", "transfer_number": "TR-0001",
		"status": "received", "from_warehouse_id": "w-src", "to_warehouse_id": "w-dst",
	})
	data := map[string]any{"notes": "late truck", "transfer_number": "TR-0002", "transferred_at": "2026-01-01"}
	if err := stockTransferBeforeUpdateHook(crud.NewCRUDPort(mockRepo))(ctx, "st-1", data); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["transfer_number"]; ok || data["notes"] != "late truck" || data["transferred_at"] != nil {
		t.Fatalf("transfer update = %v, want only the notes", data)
	}

	mockRepo.Seed("StockCount", map[string]any{
		"id": "sc-1", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "w-src", "status": "approved",
		"count_number": "SC-0001", "counted_by": "u1",
	})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mockRepo), events.NewBus(), &stubInventoryTxManager{})).(*DefaultService)
	data = map[string]any{"notes": "recount aisle 3", "count_number": "SC-0002", "counted_by": "u2", "approved_by": "u2"}
	if err := svc.stockCountBeforeUpdateHook(ctx, "sc-1", data); err != nil {
		t.Fatal(err)
	}
	if len(data) != 1 || data["notes"] != "recount aisle 3" {
		t.Fatalf("count update = %v, want only the notes", data)
	}
}

// A transfer or count created again under the id of one already recorded (a
// retry whose response was lost) returns it rather than recording a second.
func TestCreateUnderTheSameIDReturnsTheRecordedDocument(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	const transferID = "6f1b8a52-3c1e-4d4e-9f0a-1b2c3d4e5f60"
	req := types.CreateStockTransferRequest{
		ID: transferID, FromWarehouseID: "w-src", ToWarehouseID: "w-dst",
		Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 1}},
	}
	for i := 0; i < 2; i++ {
		res, err := svc.CreateStockTransfer(ctx, req)
		if err != nil || res.TransferID != transferID {
			t.Fatalf("attempt %d: res = %+v, err = %v", i+1, res, err)
		}
	}
	if rows, _, _ := repo.List(ctx, "StockTransfer", map[string]any{"id": transferID}, 10, 0); len(rows) != 1 {
		t.Fatalf("transfers = %d, want 1", len(rows))
	}
	if rows, _, _ := repo.List(ctx, "StockTransferItem", map[string]any{"stock_transfer_id": transferID}, 10, 0); len(rows) != 1 {
		t.Fatalf("transfer lines = %d, want 1", len(rows))
	}

	const countID = "0c9d8e7f-6a5b-4c3d-8e2f-1a0b9c8d7e6f"
	for i := 0; i < 2; i++ {
		res, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
			ID: countID, WarehouseID: "w-src", Items: []map[string]any{{"product_id": "p1", "counted_quantity": 2.0}},
		})
		if err != nil || res.StockCountID != countID {
			t.Fatalf("count attempt %d: res = %+v, err = %v", i+1, res, err)
		}
	}
	if rows, _, _ := repo.List(ctx, "StockCountItem", map[string]any{"stock_count_id": countID}, 10, 0); len(rows) != 1 {
		t.Fatalf("count lines = %d, want 1", len(rows))
	}
	if _, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{ID: "not-a-uuid", WarehouseID: "w-src"}); !apperr.IsBadRequest(err) {
		t.Fatalf("a non-UUID id: want validation error, got %v", err)
	}
}
