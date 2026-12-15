package pluginkit

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Registry stores plugin manifests discovered at package init time.
// It is safe for concurrent use and can be injected for tests or alternate
// composition roots, while package-level helpers continue to delegate to the
// default registry for backward compatibility.
type Registry struct {
	mu        sync.RWMutex
	manifests map[string]Manifest
	failed    map[string]error
}

// NewRegistry creates an empty manifest registry.
func NewRegistry() *Registry {
	return &Registry{
		manifests: make(map[string]Manifest),
		failed:    make(map[string]error),
	}
}

var defaultRegistry = NewRegistry()

// DefaultRegistry returns the process-wide plugin manifest registry used by the
// package-level helpers.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

// Register adds a plugin manifest to the global registry. If the manifest
// is invalid or a duplicate, it is stored in the failed registry and skipped
// rather than panicking, allowing graceful boot degradation.
func Register(m Manifest) {
	DefaultRegistry().Register(m)
}

// Register adds a plugin manifest to the registry. If the manifest is invalid
// or a duplicate, it is stored in the failed registry and skipped rather than
// panicking, allowing graceful boot degradation.
func (r *Registry) Register(m Manifest) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if m.ValidationError != nil {
		r.recordFailureLocked(m.ID, fmt.Errorf("invalid manifest: %w", m.ValidationError))
		return
	}
	if err := m.Validate(); err != nil {
		r.recordFailureLocked(m.ID, fmt.Errorf("invalid manifest: %w", err))
		return
	}
	if _, dup := r.manifests[m.ID]; dup {
		r.recordFailureLocked(m.ID, fmt.Errorf("duplicate plugin id %q", m.ID))
		return
	}

	for _, exist := range r.manifests {
		for _, r1 := range manifestRoutes(m) {
			for _, r2 := range manifestRoutes(exist) {
				// Compare on placeholder-normalized shape: "/x/{a}" and "/x/{b}"
				// are the same route as far as RouteOwner's segment matching is
				// concerned, so they must collide at registration rather than
				// resolve non-deterministically at request time.
				if NormalizeRouteShape(r1) == NormalizeRouteShape(r2) {
					r.recordFailureLocked(m.ID, fmt.Errorf("route collision: prefix %q already registered by plugin %q", r1, exist.ID))
					return
				}
			}
		}

		// Function-name collision detection. The host's FunctionOwner index keys
		// the per-function enablement gate by function name; if two plugins
		// declared the same name it would bind to whichever registered last,
		// letting a request reach a disabled plugin's function. Reject the
		// duplicate the same way route collisions are rejected.
		for _, f1 := range m.Functions {
			for _, f2 := range exist.Functions {
				if f1 == f2 {
					r.recordFailureLocked(m.ID, fmt.Errorf("function collision: name %q already registered by plugin %q", f1, exist.ID))
					return
				}
			}
		}
	}

	r.manifests[m.ID] = m
}

// recordFailureLocked stores a registration failure under a unique key. Failed
// manifests can share an ID (two plugins registered with the same ID) or have
// none at all (empty-ID validation failures); keying the map naively by m.ID
// would overwrite earlier failures, hiding all but one from LogFailed and from
// the boot-abort diagnostics. Callers must hold r.mu.
func (r *Registry) recordFailureLocked(id string, err error) {
	key := id
	if key == "" {
		key = "(missing id)"
	}
	base := key
	for n := 2; ; n++ {
		if _, taken := r.failed[key]; !taken {
			break
		}
		key = fmt.Sprintf("%s#%d", base, n)
	}
	r.failed[key] = err
}

// All returns every registered manifest, sorted by ID for stable output.
func All() []Manifest {
	return DefaultRegistry().All()
}

// All returns every registered manifest, sorted by ID for stable output.
func (r *Registry) All() []Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Manifest, 0, len(r.manifests))
	for _, m := range r.manifests {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Failed returns all plugins that failed to register due to validation errors.
func Failed() map[string]error {
	return DefaultRegistry().Failed()
}

// Failed returns all plugins that failed to register due to validation errors.
func (r *Registry) Failed() map[string]error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]error, len(r.failed))
	for k, v := range r.failed {
		out[k] = v
	}
	return out
}

// LogFailed emits one structured ERROR line per plugin that failed to register
// and returns the number of failures logged.
func (r *Registry) LogFailed(ctx context.Context) int {
	f := r.Failed()
	if len(f) == 0 {
		return 0
	}
	// Sort ids for deterministic output.
	ids := make([]string, 0, len(f))
	for id := range f {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.plugins.registration_failed",
			slog.String("plugin", id),
			slog.String("error", f[id].Error()),
			slog.String("note", "plugin dropped from runtime; fix manifest/route collision or it stays missing"),
		)
	}
	return len(f)
}
