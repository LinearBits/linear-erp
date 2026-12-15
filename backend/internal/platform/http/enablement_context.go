package http

import (
	"context"
)

type pluginEnablementContextKey struct{}

// WithPluginEnablementResult stores a plugin enablement decision on the request context
// so inner gates skip redundant IsEnabled lookups (PERF).
func WithPluginEnablementResult(ctx context.Context, pluginID string, enabled bool) context.Context {
	m := PluginEnablementResultsFromContext(ctx)
	if m == nil {
		m = make(map[string]bool, 1)
	} else {
		next := make(map[string]bool, len(m)+1)
		for k, v := range m {
			next[k] = v
		}
		m = next
	}
	m[pluginID] = enabled
	return context.WithValue(ctx, pluginEnablementContextKey{}, m)
}

// PluginEnablementResultsFromContext returns cached enablement decisions from the outer gate.
func PluginEnablementResultsFromContext(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(pluginEnablementContextKey{}).(map[string]bool)
	return m
}

// PluginEnablementFromContext reports whether pluginID was already checked on this request.
func PluginEnablementFromContext(ctx context.Context, pluginID string) (enabled bool, ok bool) {
	m := PluginEnablementResultsFromContext(ctx)
	if m == nil {
		return false, false
	}
	enabled, ok = m[pluginID]
	return enabled, ok
}
