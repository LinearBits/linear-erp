package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestLandedCostGenericWriteIsRefused(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := context.Background()
	if _, err := svc.LandedCosts().Create(ctx, map[string]any{"goods_receipt_id": "gr1", "total_cost": 40}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.LandedCosts().Update(ctx, "lc1", map[string]any{"total_cost": 1}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.LandedCosts().Delete(ctx, "lc1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}
