package extensions

import (
	"sync"
)

// Registry manages the lifecycle and invocation of plugin extension slots.
type Registry interface {
	// RegisterProvider registers a custom provider (e.g., a custom discount calculator).
	RegisterProvider(slotName string, provider any)

	// GetProviders returns all registered providers for a slot.
	GetProviders(slotName string) []any
}

type defaultRegistry struct {
	mu        sync.RWMutex
	providers map[string][]any
}

// NewRegistry creates a new standard Extension Registry.
func NewRegistry() Registry {
	return &defaultRegistry{
		providers: make(map[string][]any),
	}
}

func (r *defaultRegistry) RegisterProvider(slotName string, provider any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[slotName] = append(r.providers[slotName], provider)
}

func (r *defaultRegistry) GetProviders(slotName string) []any {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Return a copy of the slice to avoid race conditions if caller modifies the slice
	providers := r.providers[slotName]
	out := make([]any, len(providers))
	copy(out, providers)
	return out
}
