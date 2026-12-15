package app

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func applyPluginCapabilityGates(services *ModuleServices) {
	// Enforce per-tenant plugin gating on capability consumption, not just on
	// HTTP routes: every pluginkit.Resolve for a capability provided by a
	// plugin that is disabled for the tenant in ctx is denied. The requires
	// gate needs no installation: Resolve checks the resolving plugin's
	// manifest on the active Host.
	host, enabled, reg := services.Plugins, services.PluginEnabled, services.ServiceRegistry
	host.SetEnablementGate(func(ctx context.Context, capability string) error {
		return pluginkit.CheckProviderEnabled(ctx, host, enabled, reg, capability)
	})
}
