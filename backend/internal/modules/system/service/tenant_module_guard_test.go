package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTenantModuleToggleOwnsEnablement(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	modules := newTenantModuleService(deps)
	ctx := context.Background()
	payload := map[string]any{
		"module_code": "sales", "enabled": true, "status": "active", "amount_paid": 49,
	}
	if _, err := modules.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must not turn a module on")
	}
	if _, err := modules.Update(ctx, "tm-1", map[string]any{"amount_paid": 0, "status": "active"}); err == nil {
		t.Fatal("a generic update must not change what was paid or the status")
	}
	if err := modules.Delete(ctx, "tm-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
}
