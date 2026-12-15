// Package serviceregistry provides runtime capability resolution for plugin-based
// module dependencies. Services register their provided capabilities and resolve
// required capabilities through this registry, replacing compile-time imports.
package pluginkit

import (
	"context"
	"fmt"
)

// ServiceRegistry manages runtime resolution of plugin capabilities. It is the
// single source of truth for which services are available and what they provide.
// All capability lookups flow through this interface.
type ServiceRegistry interface {
	// Get returns the service implementing the given capability, or ErrNotFound
	// if no such service is registered. Useful for optional dependencies.
	Get(ctx context.Context, capability string) (any, error)

	// Has reports whether a single-value service is registered for the capability.
	// Thread-safe (read-locked). Used by boot-time validation to cross-check that
	// every manifest-declared capability is actually present in the runtime.
	Has(capability string) bool

	// RegisteredCapabilities returns the sorted list of capability keys currently
	// registered. Thread-safe (read-locked). Intended for diagnostics and
	// boot-time validation, not the hot request path.
	RegisteredCapabilities() []string

	// Register associates a service with a capability. Called during module init().
	// Panics if capability is already registered (first-one-wins, not override).
	Register(capability string, service any)

	// RegisterAll associates a service with multiple capabilities.
	RegisterAll(service any, capabilities ...string)

	// RegisterWithOrigin associates a service with a capability AND records which
	// plugin/module ID provided it. Use this when the caller knows the owner; it
	// enables attribution in ListProviders and diagnostic tooling.
	RegisterWithOrigin(capability, originID string, service any)

	// ListProviders returns metadata about every registered service, sorted by
	// capability. For diagnostics and the plugin health endpoint only.
	ListProviders() []ProviderInfo

	// OriginPlugin returns the plugin/module ID that registered capability, if recorded.
	OriginPlugin(capability string) (string, bool)

	// Deregister removes a single capability registration. Idempotent when absent.
	Deregister(capability string)
}

// ProviderInfo describes a single registered service for diagnostic purposes.
type ProviderInfo struct {
	Capability string `json:"capability"`
	OriginID   string `json:"origin_id"` // plugin/module that registered it
}

// Errors returned by the registry.
var (
	// ErrNotFound is returned when a capability is not registered.
	ErrNotFound = &registryError{"capability not registered"}
)

// MustRegistry type-checks an untyped registry hook argument and returns it as
// a ServiceRegistry. It panics with a clearer wiring error than a raw type
// assertion when module capability registration is called with the wrong value.
func MustRegistry(registry any) ServiceRegistry {
	reg, ok := registry.(ServiceRegistry)
	if !ok || reg == nil {
		panic(fmt.Sprintf("serviceregistry: expected ServiceRegistry, got %T", registry))
	}
	return reg
}

type registryError struct {
	msg string
}

func (e *registryError) Error() string { return e.msg }
