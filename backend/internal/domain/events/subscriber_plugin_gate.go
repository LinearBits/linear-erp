package events

import (
	"context"
	"strings"
)

// PluginEnabledFn reports whether a plugin is enabled for a tenant.
type PluginEnabledFn func(ctx context.Context, tenantID, pluginID string) (bool, error)

// WithSubscriberPluginGate wraps a handler so it runs only when pluginID is
// enabled for event.TenantID. When check is nil or tenantID is empty, the
// handler runs unconditionally (boot/tests). A failed enablement lookup is
// returned so the outbox retries the event rather than marking it handled.
func WithSubscriberPluginGate(pluginID string, check PluginEnabledFn, handler Handler) Handler {
	if handler == nil {
		return nil
	}
	pluginID = strings.TrimSpace(pluginID)
	return func(ctx context.Context, event Event) error {
		if check != nil && strings.TrimSpace(event.TenantID) != "" {
			enabled, err := check(ctx, event.TenantID, pluginID)
			if err != nil {
				return err
			}
			if !enabled {
				return nil
			}
		}
		return handler(ctx, event)
	}
}
