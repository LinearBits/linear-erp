package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTransferAndCountLinesRefuseGenericWrites(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := context.Background()
	for _, line := range []crud.Service{svc.StockTransferItems(), svc.StockCountItems()} {
		if _, err := line.Create(ctx, map[string]any{"quantity": 4}); err == nil {
			t.Fatal("a generic create must be refused")
		}
		if _, err := line.Update(ctx, "line-1", map[string]any{"quantity": 1}); err == nil {
			t.Fatal("a generic update must be refused")
		}
		if err := line.Delete(ctx, "line-1"); err == nil {
			t.Fatal("a generic delete must be refused")
		}
	}
}
