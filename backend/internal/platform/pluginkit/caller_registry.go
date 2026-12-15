package pluginkit

// callerRegistry is a ServiceRegistry bound to the plugin that resolves
// through it. Resolve attributes every lookup made through it to pluginID and
// applies the requires gate against that plugin's manifest.
type callerRegistry struct {
	ServiceRegistry
	pluginID string
}

// ForPlugin returns reg bound to pluginID. The composition root hands each
// module a registry bound to its own plugin ID, so a capability resolved by a
// module is checked against the module's own manifest regardless of which
// request or event led to the call.
func ForPlugin(reg ServiceRegistry, pluginID string) ServiceRegistry {
	if pluginID == "" {
		return reg
	}
	if bound, ok := reg.(callerRegistry); ok {
		reg = bound.ServiceRegistry
	}
	return callerRegistry{ServiceRegistry: reg, pluginID: pluginID}
}

// callerOf returns the plugin ID reg is bound to, or "" for the platform's
// unbound registry.
func callerOf(reg ServiceRegistry) string {
	if bound, ok := reg.(callerRegistry); ok {
		return bound.pluginID
	}
	return ""
}
