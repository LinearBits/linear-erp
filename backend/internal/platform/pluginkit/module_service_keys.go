package pluginkit

// Builtin ModuleServices field keys. Use these with BindModuleService instead of
// string literals so RegisterExtension stays reserved for Cap* overflow keys
// (see PLUGIN_KERNEL.md). Values must match app.builtinModuleServiceBindings.
//
// ModuleServiceSystem remains a BindModuleService key that lands in the overflow
// map (no typed ModuleServices field) so auth can resolve the system service for
// OIDC config bootstrap without a composition-root typed binding.
const (
	ModuleServiceAuth      = "auth"
	ModuleServiceCatalog   = "catalog"
	ModuleServiceSales     = "sales"
	ModuleServiceInventory = "inventory"
	ModuleServiceFinance   = "finance"
	ModuleServicePOS       = "pos"
	ModuleServiceSystem    = "system"
	ModuleServiceTest      = "test"
)

// BindModuleService writes a domain service onto the typed ModuleServices field
// for a builtin key (auth, sales, …). Prefer this over RegisterExtension for
// module bootstrap; RegisterExtension remains for Cap* overflow registrations.
func BindModuleService(ms ModuleServices, key string, svc any) {
	if ms == nil {
		return
	}
	ms.RegisterExtension(key, svc)
}
