package pluginkit

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ValidateManifestRegistry requires every capability a plugin declares in
// Requires to be registered in the runtime registry before the server takes
// traffic. The host already checked that each one has a provider (or is a
// platform capability such as platform.crud); this catches a provider that
// declared a capability but never registered it, which would otherwise
// surface as "unavailable" at request time.
func ValidateManifestRegistry(ctx context.Context, host *Host, reg ServiceRegistry) error {
	if host == nil || reg == nil {
		return nil
	}
	var missing []string
	for _, m := range host.Manifests() {
		for _, req := range m.Requires {
			if reg.Has(string(req)) {
				continue
			}
			logging.InfraEvent(
				ctx, slog.LevelError, "server.registry.capability_missing",
				slog.String("plugin", m.ID),
				slog.String("capability", string(req)),
			)
			missing = append(missing, fmt.Sprintf("%s requires %q", m.ID, req))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("serviceregistry: %d required capabilit(ies) not registered: %v", len(missing), missing)
	}
	return ValidateCriticalCapabilities(reg)
}

// ValidateCriticalCapabilities ensures security-critical capabilities are registered
// with a real implementation before the server accepts traffic.
func ValidateCriticalCapabilities(reg ServiceRegistry) error {
	if reg == nil {
		return fmt.Errorf("serviceregistry: nil registry")
	}
	if !reg.Has(plugincaps.CapAuthorization) {
		return fmt.Errorf("serviceregistry: auth capability %q not registered — server cannot start without AuthorizationPort", plugincaps.CapAuthorization)
	}
	return nil
}
