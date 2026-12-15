package inventory

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestGenericWriteCannotPostGoodsReceipt(t *testing.T) {
	for _, status := range []string{"draft", "received", "pending", "cancelled", "inspected", "completed"} {
		if err := entitypolicy.PrepareGenericCreate("GoodsReceipt", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("GoodsReceipt", map[string]any{"status": "draft"}, map[string]any{"status": "received"}); err == nil {
		t.Fatal("expected posting a receipt by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("GoodsReceipt", map[string]any{"status": "received"}, map[string]any{"status": "received"}); err != nil {
		t.Fatalf("echoing received: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("GoodsReceipt", map[string]any{"receipt_number": "GR-1", "warehouse_id": "wh-1", "items": []any{}}); err != nil {
		t.Fatalf("omitting status is still a policy-level create: %v", err)
	}
}

func TestGoodsReceiptServiceRefusesAGenericWrite(t *testing.T) {
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     repo,
		Registry: pluginkit.NewServiceRegistry(),
	}))
	ctx := context.Background()
	if _, err := svc.GoodsReceipts().Create(ctx, map[string]any{
		"receipt_number": "GR-1",
		"warehouse_id":   "wh-1",
		"items":          []any{map[string]any{"quantity": 4}},
	}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.GoodsReceipts().Update(ctx, "r-1", map[string]any{"status": "received", "items": []any{}}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.GoodsReceipts().Delete(ctx, "r-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}
