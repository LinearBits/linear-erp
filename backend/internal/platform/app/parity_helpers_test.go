package app

import (
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// stubMissingCapabilities registers a placeholder for every capability an
// in-set plugin provides or requires that registry does not hold yet, so a
// manifest check can run without building the modules.
func stubMissingCapabilities(host *pluginkit.Host, registry pluginkit.ServiceRegistry) {
	for _, m := range host.Manifests() {
		for _, req := range m.Requires {
			if _, inSet := host.Provider(req); !inSet {
				continue
			}
			if !registry.Has(string(req)) {
				registry.Register(string(req), struct{}{})
			}
		}
		for _, capability := range m.Provides {
			if !registry.Has(string(capability)) {
				registry.Register(string(capability), struct{}{})
			}
		}
	}
}
