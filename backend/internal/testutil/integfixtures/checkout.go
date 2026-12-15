package integfixtures

import (
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/commands"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// WireCheckoutCommands registers command-bus checkout handlers on the function registry.
func WireCheckoutCommands(registry *functions.Registry, salesSvc salesservice.Service) {
	svcReg := pluginkit.NewServiceRegistry()
	pluginkit.RegisterCapability(svcReg, pluginkit.SalesCheckoutCapability, salesmodule.NewCheckoutPort(salesSvc))
	bus := commands.NewBus(nil)
	commands.WireBus(bus, commands.WireDeps{Registry: svcReg})
	commands.AttachToRegistry(registry, bus)
}
