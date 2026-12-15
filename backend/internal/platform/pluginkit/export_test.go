package pluginkit

// SetDefaultProviderRegistryForTest replaces the process-wide registry.
// Intended for tests and alternate composition roots only.
func SetDefaultProviderRegistryForTest(reg *ProviderRegistry) {
	if reg == nil {
		reg = NewProviderRegistry()
	}
	defaultProviderRegistry = reg
}
