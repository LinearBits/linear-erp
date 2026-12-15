package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// Serials and batches come from goods receipts; the entity API edits only
// their descriptive fields and never creates or deletes them.
func TestSerialAndBatchGenericWrites(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.Seed("SerialNumber", map[string]any{"id": "sn1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "serial": "S-1", "status": "available"})
	repo.Seed("Batch", map[string]any{"id": "b1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "batch_number": "B-1", "quantity": 5.0, "status": "active"})

	if _, err := svc.SerialNumbers().Create(ctx, map[string]any{"product_id": "p1", "serial": "S-2"}); err == nil {
		t.Fatal("a serial must not be created on the entity API")
	}
	if _, err := svc.SerialNumbers().Update(ctx, "sn1", map[string]any{"status": "sold"}); err == nil {
		t.Fatal("a serial's status must not be edited")
	}
	if _, err := svc.SerialNumbers().Update(ctx, "sn1", map[string]any{"notes": "scratched box", "serial": "S-1"}); err != nil {
		t.Fatalf("notes with an unchanged echo: %v", err)
	}
	if err := svc.SerialNumbers().Delete(ctx, "sn1"); err == nil {
		t.Fatal("a serial must not be deleted")
	}
	if _, err := svc.Batches().Update(ctx, "b1", map[string]any{"quantity": 50.0}); err == nil {
		t.Fatal("a batch's quantity must not be edited")
	}
	if _, err := svc.Batches().Update(ctx, "b1", map[string]any{"expiry_date": "2027-01-31"}); err != nil {
		t.Fatalf("expiry: %v", err)
	}
	if _, err := svc.Batches().Create(ctx, map[string]any{"product_id": "p1", "batch_number": "B-2"}); err == nil {
		t.Fatal("a batch must not be created on the entity API")
	}
}

// An adjustment or transfer of a tracked product that does not name its
// serials or batch is refused.
func TestTrackedProductsRefuseUntraceableMoves(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_serial_numbers": true, "name": "Phone"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdjustStock(ctx, types.AdjustStockRequest{ProductID: "p1", WarehouseID: "w-src", AdjustmentType: "damaged", Quantity: 1}); err == nil {
		t.Fatal("a write-off of a serial-tracked product must be refused")
	}
	if _, err := svc.CreateStockTransfer(ctx, types.CreateStockTransferRequest{
		FromWarehouseID: "w-src", ToWarehouseID: "w-dst", Items: []types.CreateStockTransferLine{{ProductID: "p1", Quantity: 1}},
	}); err == nil {
		t.Fatal("a transfer of a serial-tracked product must be refused")
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("stock moved: %v", got)
	}
}
