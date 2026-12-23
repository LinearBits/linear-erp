package customers

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubModuleServices struct{}

func (stubModuleServices) RegisterExtension(string, any)   {}
func (stubModuleServices) GetExtension(string) (any, bool) { return nil, false }
func (stubModuleServices) GetServiceRegistry() any         { return nil }
func (stubModuleServices) GetExtensionRegistry() extensions.Registry {
	return extensions.NewRegistry()
}

func TestCustomersModuleManifestAndHooks(t *testing.T) {
	t.Parallel()

	mod := &CustomersModule{}
	m := mod.Manifest()
	if m.ID != "customers" {
		t.Fatalf("manifest id=%q", m.ID)
	}
	if len(m.Functions) != 7 {
		t.Fatalf("expected 7 customer functions, got %d", len(m.Functions))
	}

	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}})
	svc := service.NewService(deps)
	built := NewModule(deps, svc)
	if built == nil || built.Name() != "customers" {
		t.Fatalf("NewModule unexpected: %+v", built)
	}

	fnReg := functions.NewRegistry()
	built.RegisterFunctions(fnReg)

	r := chi.NewRouter()
	built.RegisterRoutes(r)

	capReg := pluginkit.NewServiceRegistry()
	built.RegisterCapabilities(capReg, nil)
	if !capReg.Has(plugincaps.CapCustomerLookup) || !capReg.Has(plugincaps.CapCustomerCredit) {
		t.Fatal("expected customer lookup and credit capabilities")
	}
}

func TestCustomersModuleProviderFromRegistry(t *testing.T) {
	t.Parallel()

	var provider pluginkit.ModuleProvider
	for _, np := range pluginkit.GetNamedRegisteredProviders() {
		if np.ID == "customers" {
			provider = np.Provider
			break
		}
	}
	if provider == nil {
		t.Fatal("customers module provider not registered")
	}

	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}})
	mod := provider(deps, stubModuleServices{})
	cm, ok := mod.(*CustomersModule)
	if !ok || cm.Manifest().ID != "customers" {
		t.Fatalf("provider mod=%+v", mod)
	}
}
