package dashboard

import (
	"testing"

	dashboardservice "github.com/LinearBits/linear-erp/internal/modules/dashboard/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNewModule(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg})
	dashSvc := dashboardservice.NewService(deps)
	cfgSvc := dashboardservice.NewConfigService(deps, dashSvc)

	mod := NewModule(deps, dashSvc, cfgSvc)
	if mod == nil {
		t.Fatal("expected module")
	}
	if mod.Name() != "dashboard" {
		t.Fatalf("name=%q", mod.Name())
	}
	if mod.Manifest().ID != "dashboard" {
		t.Fatalf("manifest ID=%q", mod.Manifest().ID)
	}
}

func TestDashboardModule_RegisterHooks(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg})
	dashSvc := dashboardservice.NewService(deps)
	cfgSvc := dashboardservice.NewConfigService(deps, dashSvc)
	mod := NewModule(deps, dashSvc, cfgSvc)

	fnReg := functions.NewRegistry()
	mod.RegisterFunctions(fnReg)

	mod.RegisterPublicRoutes(nil)
	mod.RegisterSubscribers(nil)
}

func TestDashboardManifest(t *testing.T) {
	m := &DashboardModule{}
	manifest := m.Manifest()
	if manifest.ID != "dashboard" {
		t.Fatalf("manifest ID=%q", manifest.ID)
	}
	if len(manifest.Functions) < 10 {
		t.Fatalf("expected dashboard functions, got %d", len(manifest.Functions))
	}
	if len(manifest.Entities) != 0 {
		t.Fatalf("expected no generic entities, got %d", len(manifest.Entities))
	}
}
