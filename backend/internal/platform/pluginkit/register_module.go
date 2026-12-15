package pluginkit

// RegisterModule registers both the plugin manifest and the module provider
// in one call — the canonical registration path (PLUGIN_KERNEL.md).
// Prefer this over registering a manifest and provider separately.
// The provider is keyed by m.ID so selective boot can skip inactive factories.
func RegisterModule(m Manifest, p ModuleProvider) {
	Register(m)
	RegisterNamedProvider(m.ID, p)
}
