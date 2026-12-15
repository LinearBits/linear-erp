package sales

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/commands"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSalesManifestFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
		EventBus: events.NewBus(),
	}))

	service.RegisterFunctions(reg, svc)
	bus := commands.NewBus(nil)
	commandRegistry := pluginkit.NewServiceRegistry()
	commandRegistry.Register(plugincaps.CapSalesCheckout, NewCheckoutPort(svc))
	commands.WireBus(bus, commands.WireDeps{Registry: commandRegistry})
	commands.AttachToRegistry(reg, bus)

	for _, fn := range salesManifest.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in sales manifest but not registered", fn)
		}
	}
}
