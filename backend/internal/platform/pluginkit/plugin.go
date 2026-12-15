package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// Plugin is a feature module that also publishes a [Manifest]. Modules opt in by
// implementing Manifest() in addition to the existing Module hooks; the
// host then discovers their declared identity, dependencies and capabilities.
//
// Implementing Plugin is optional and additive: a plain Module keeps
// working unchanged, it simply doesn't participate in capability validation,
// per-tenant gating or the plugin catalogue.
type Plugin interface {
	Module
	Manifest() Manifest
}

// PluginLifecycle is an optional interface a Plugin may implement to receive
// callbacks when a tenant enables or disables it via the toggle handler.
// Both methods run after the enablement row commits, only when the effective
// state changed. An error does not roll the row back; the outbox retries the
// hook. Implementations must be idempotent.
type PluginLifecycle interface {
	// OnInstall is called when a tenant transitions the plugin to enabled.
	OnInstall(ctx context.Context, tenantID string) error
	// OnUninstall is called when a tenant transitions the plugin to disabled.
	OnUninstall(ctx context.Context, tenantID string) error
}

// NoOpMethods is an embeddable struct that provides no-op implementations of the
// Module lifecycle hooks. Modules that handle all initialization via RegisterRoutes
// can embed this to avoid repetitive placeholder methods.
type NoOpMethods struct{}

func (NoOpMethods) RegisterPublicRoutes(any)        {}
func (NoOpMethods) RegisterFunctions(any)           {}
func (NoOpMethods) RegisterSubscribers(*events.Bus) {}
