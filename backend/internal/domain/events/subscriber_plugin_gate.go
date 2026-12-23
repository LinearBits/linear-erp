package events

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PluginEnabledFn reports whether a plugin is enabled for a tenant.
type PluginEnabledFn func(ctx context.Context, tenantID, pluginID string) (bool, error)

// PluginEnabledForEvent reports whether pluginID is enabled for the company of
// the event, or for its tenant when it names none. The outbox delivers without
// a scope, so the question carries the event's. With a nil check or an event
// without a tenant (boot/tests) everything is on.
func PluginEnabledForEvent(ctx context.Context, pluginID string, check PluginEnabledFn, event Event) (bool, error) {
	if check == nil || strings.TrimSpace(event.TenantID) == "" {
		return true, nil
	}
	asked := tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: event.CompanyID})
	return check(asked, event.TenantID, strings.TrimSpace(pluginID))
}

// WithSubscriberPluginGate wraps a handler so it runs only when pluginID is
// enabled for the event (PluginEnabledForEvent). A failed enablement lookup is
// returned so the outbox retries the event rather than marking it handled.
//
// A skipped event counts as handled and never comes back, so gate only what
// makes something new. What undoes work the plugin did while it was on (a void,
// a return, a departure) has to run while it is off too.
func WithSubscriberPluginGate(pluginID string, check PluginEnabledFn, handler Handler) Handler {
	if handler == nil {
		return nil
	}
	return func(ctx context.Context, event Event) error {
		if enabled, err := PluginEnabledForEvent(ctx, pluginID, check, event); err != nil || !enabled {
			return err
		}
		return handler(ctx, event)
	}
}
