package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestStockLedgerGenericWriteIsRefused(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := context.Background()
	if _, err := svc.StockLevels().Create(ctx, map[string]any{
		"product_id": "p1", "warehouse_id": "wh-1", "quantity_on_hand": 9,
	}); err == nil {
		t.Fatal("a generic stock level create must be refused")
	}
	if _, err := svc.StockLevels().Update(ctx, "sl-1", map[string]any{"quantity_on_hand": 1}); err == nil {
		t.Fatal("a generic stock level update must be refused")
	}
	if err := svc.StockLevels().Delete(ctx, "sl-1"); err == nil {
		t.Fatal("a generic stock level delete must be refused")
	}
	if _, err := svc.Movements().Create(ctx, map[string]any{"quantity": 4}); err == nil {
		t.Fatal("a generic stock movement create must be refused")
	}
	if _, err := svc.Movements().Update(ctx, "mv-1", map[string]any{"quantity": 1}); err == nil {
		t.Fatal("a generic stock movement update must be refused")
	}
	if err := svc.Movements().Delete(ctx, "mv-1"); err == nil {
		t.Fatal("a generic stock movement delete must be refused")
	}
}
