package templateengine

import "sync"

// PartialRegistry is an in-memory store of named Handlebars partials.
// Partials are loaded from the DB at startup and from built-in defaults.
type PartialRegistry struct {
	mu       sync.RWMutex
	partials map[string]string
}

// NewPartialRegistry creates a new registry pre-loaded with built-in partials.
func NewPartialRegistry() *PartialRegistry {
	r := &PartialRegistry{
		partials: make(map[string]string),
	}
	r.loadBuiltIns()
	return r
}

// Register adds or updates a partial by name.
func (r *PartialRegistry) Register(name, content string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.partials[name] = content
}

// All returns a copy of all registered partials (name -> content).
func (r *PartialRegistry) All() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cp := make(map[string]string, len(r.partials))
	for k, v := range r.partials {
		cp[k] = v
	}
	return cp
}

// Get retrieves a partial by name.
func (r *PartialRegistry) Get(name string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.partials[name]
	return v, ok
}
