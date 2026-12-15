package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTaxEntryGenericWriteIsRefused(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: pluginkit.NewServiceRegistry(),
	}), nil).(*DefaultService)
	ctx := context.Background()
	if _, err := svc.Entries().Create(ctx, map[string]any{"amount": 12.5, "status": "applied"}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Entries().Update(ctx, "e1", map[string]any{"amount": 1, "status": "voided"}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Entries().Delete(ctx, "e1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}
