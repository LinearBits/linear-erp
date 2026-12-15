package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTipEntryGenericWriteIsRefused(t *testing.T) {
	cfg := crud.EntityConfigFor("TipEntry", "tips")
	LockTipEntry(&cfg)
	svc := crud.NewCompositeServiceFromDeps(cfg, depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: pluginkit.NewServiceRegistry(),
	}))
	ctx := context.Background()
	if _, err := svc.Create(ctx, map[string]any{"amount": 5, "status": "paid"}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Update(ctx, "tip-1", map[string]any{"amount": 1, "status": "voided"}); err == nil {
		t.Fatal("a generic update must be refused")
	}
	if err := svc.Delete(ctx, "tip-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}
