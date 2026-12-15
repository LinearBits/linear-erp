package returns

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	port := NewReturnsProcessPort(m.deps)
	pluginkit.RegisterCapabilityBindingsFrom(registry, "returns",
		pluginkit.BindCapability(plugincaps.CapReturnsProcess, port),
	)
}
