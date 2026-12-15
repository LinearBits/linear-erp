package system

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubSystemLookupRepo struct {
	repomock.NoOp
	tenant *types.Tenant
}

func TestManifestDoesNotAdvertiseUnsupportedFunctions(t *testing.T) {
	for _, name := range []string{"generateBackup", "fixEmployeeRoles"} {
		if slices.Contains(systemManifest.Functions, name) {
			t.Fatalf("unsupported function %q must not be declared", name)
		}
	}
}

func (r *stubSystemLookupRepo) GetTenantByHosts(_ context.Context, _ []string) (*types.Tenant, error) {
	return r.tenant, nil
}

func TestNewModule_RegistersSystemLookupCapability(t *testing.T) {
	systemRepo := &stubSystemLookupRepo{
		tenant: &types.Tenant{BaseModel: store.BaseModel{ID: "tenant-1"}, Name: "Acme", Host: "acme"},
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config(), Registry: pluginkit.NewServiceRegistry()})
	svc := service.NewService(deps, nil, nil)
	mod := NewModule(deps, svc, systemRepo)

	capReg := pluginkit.NewServiceRegistry()
	mod.RegisterCapabilities(capReg, nil)

	port, err := pluginkit.ResolveCapability(context.Background(), capReg, pluginkit.SystemLookupCapability)
	if err != nil {
		t.Fatalf("resolve system lookup capability: %v", err)
	}

	tenantMap, err := port.GetTenantByHosts(context.Background(), []string{"acme"})
	if err != nil {
		t.Fatalf("GetTenantByHosts: %v", err)
	}
	if tenantMap["id"] != "tenant-1" {
		t.Fatalf("tenant id = %v, want tenant-1", tenantMap["id"])
	}
}
