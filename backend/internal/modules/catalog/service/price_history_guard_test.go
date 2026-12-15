package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPriceHistoryGenericWriteIsRefused(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repo),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := context.Background()
	if _, err := svc.PriceHistories().Create(ctx, map[string]any{"product_id": "p1", "price": 9}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.PriceHistories().Update(ctx, "h1", map[string]any{"price": 4}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.PriceHistories().Delete(ctx, "h1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if _, err := svc.PriceHistories().Archive(ctx, "h1"); err == nil {
		t.Fatal("a generic archive must be refused")
	}
	if _, err := svc.PriceHistories().Void(ctx, "h1"); err == nil {
		t.Fatal("a generic void must be refused")
	}
}
