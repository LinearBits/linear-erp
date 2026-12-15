package pluginkit

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// serviceEntry stores the registered service along with its origin metadata.
type serviceEntry struct {
	service  any
	originID string // plugin/module that registered this service
}

// resolver is the default implementation of ServiceRegistry.
// It is thread-safe for concurrent reads/writes.
type resolver struct {
	mu       sync.RWMutex
	services map[string]serviceEntry
}

// New creates a new service registry with thread-safe access patterns.
func NewServiceRegistry() ServiceRegistry {
	return &resolver{
		services: make(map[string]serviceEntry),
	}
}

// Get returns the single service for a capability, or ErrNotFound.
func (r *resolver) Get(ctx context.Context, capability string) (any, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	e, ok := r.services[capability]
	if !ok {
		return nil, ErrNotFound
	}
	return e.service, nil
}

// Has reports whether a service is registered for the capability.
func (r *resolver) Has(capability string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.services[capability]
	return ok
}

// RegisteredCapabilities returns the sorted list of registered capability keys.
func (r *resolver) RegisteredCapabilities() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	caps := make([]string, 0, len(r.services))
	for c := range r.services {
		caps = append(caps, c)
	}
	sort.Strings(caps)
	return caps
}

// Register associates a single service with a capability.
// Panics if the capability is already registered (fail-fast on conflicts).
func (r *resolver) Register(capability string, service any) {
	r.RegisterWithOrigin(capability, "", service)
}

// RegisterAll registers a single service under multiple capabilities.
func (r *resolver) RegisterAll(service any, capabilities ...string) {
	if service == nil {
		panic("cannot register nil service")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, capability := range capabilities {
		if _, exists := r.services[capability]; exists {
			panic(fmt.Sprintf("capability %q already registered (first-one-wins policy)", capability))
		}
		r.services[capability] = serviceEntry{service: service}
	}
}

// RegisterWithOrigin associates a service with a capability AND records the
// plugin/module that provided it. Panics on nil service or duplicate capability.
func (r *resolver) RegisterWithOrigin(capability, originID string, service any) {
	if service == nil {
		panic(fmt.Sprintf("cannot register nil service for capability %q", capability))
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.services[capability]; exists {
		panic(fmt.Sprintf("capability %q already registered (first-one-wins policy)", capability))
	}

	r.services[capability] = serviceEntry{service: service, originID: originID}
}

// ListProviders returns metadata about every registered service, sorted by
// capability. Intended for diagnostics and the plugin health endpoint only.
func (r *resolver) ListProviders() []ProviderInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]ProviderInfo, 0, len(r.services))
	for cap, e := range r.services {
		result = append(result, ProviderInfo{Capability: cap, OriginID: e.originID})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Capability < result[j].Capability })
	return result
}

// OriginPlugin returns the plugin/module ID recorded via RegisterWithOrigin.
func (r *resolver) OriginPlugin(capability string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.services[capability]
	if !ok || e.originID == "" {
		return "", false
	}
	return e.originID, true
}

// Deregister removes a single capability registration. Idempotent when absent.
func (r *resolver) Deregister(capability string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.services, capability)
}
