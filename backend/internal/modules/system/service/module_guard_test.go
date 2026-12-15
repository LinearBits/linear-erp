package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestModuleCatalogRefusesGenericWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	modules := newModuleService(deps)
	ctx := context.Background()
	payload := map[string]any{"code": "inventory", "name": "Inventory", "is_core": true, "is_system": true}
	if _, err := modules.Create(ctx, payload); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := modules.Update(ctx, "module-1", map[string]any{"is_core": true}); err == nil {
		t.Fatal("a generic update must not mark a module core")
	}
	if err := modules.Delete(ctx, "module-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if _, err := modules.Archive(ctx, "module-1"); err == nil {
		t.Fatal("a module must not be archived by a generic save")
	}
}
