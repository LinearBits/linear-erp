package loyalty

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapLoyaltyPoints, NewLoyaltyPointsPort(m.svc, m.domain)),
		pluginkit.BindCapability(plugincaps.CapSalesLoyalty, m.domain),
		pluginkit.BindCapability(plugincaps.CapCustomerPoints, plugincaps.CustomerPointsPort(m.domain)),
	)
}

var _ pluginkit.CapabilityRegistrar = (*Module)(nil)
