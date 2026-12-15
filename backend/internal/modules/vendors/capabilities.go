package vendors

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	port := NewVendorLookupPort(m.svc)
	pluginkit.RegisterCapabilityBindingsFrom(registry, "vendors",
		pluginkit.BindCapability(plugincaps.CapVendorLookup, port),
	)
}
