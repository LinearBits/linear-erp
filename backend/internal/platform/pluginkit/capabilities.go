package pluginkit

type CapabilityBinding struct {
	Capability string
	Service    any
}

func BindCapability(capability string, service any) CapabilityBinding {
	return CapabilityBinding{
		Capability: capability,
		Service:    service,
	}
}

// RegisterCapabilityBindings registers each binding on the host capability
// registry — the single runtime source of truth for capability lookups.
//
// Prefer RegisterCapabilityBindingsFrom when the caller knows the owning
// module ID so ValidateManifestParity reverse checks can attribute the bind.
func RegisterCapabilityBindings(registry ServiceRegistry, bindings ...CapabilityBinding) {
	RegisterCapabilityBindingsFrom(registry, "", bindings...)
}

// RegisterCapabilityBindingsFrom is like RegisterCapabilityBindings but records
// originID via RegisterWithOrigin for reverse manifest parity.
func RegisterCapabilityBindingsFrom(registry ServiceRegistry, originID string, bindings ...CapabilityBinding) {
	if registry == nil {
		panic("pluginkit: expected non-nil capability registry")
	}
	for _, binding := range bindings {
		if originID == "" {
			registry.Register(binding.Capability, binding.Service)
			continue
		}
		registry.RegisterWithOrigin(binding.Capability, originID, binding.Service)
	}
}
