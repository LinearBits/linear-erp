package pluginkit

import (
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewHost validates the manifests and computes a deterministic startup order.
// It returns an error describing the first structural problem it finds:
// invalid manifest, duplicate ID, a route or function name claimed by two
// plugins, a missing dependency, a duplicate capability provider, an unsatisfied
// required capability (or an unknown used capability), or a dependency cycle.
func NewHost(ms []Manifest) (*Host, error) {
	h := &Host{
		byID:           make(map[string]Manifest, len(ms)),
		provider:       make(map[Capability]string),
		funcByPlugin:   make(map[string]string),
		routeByPlugin:  make(map[string]string),
		entityByPlugin: make(map[string]string),
	}
	for _, m := range ms {
		if err := m.Validate(); err != nil {
			return nil, err
		}
		if _, dup := h.byID[m.ID]; dup {
			err := fmt.Errorf("plugin host: duplicate plugin id %q", m.ID)
			logHostValidation("host.duplicate_id", err, slog.String("plugin", m.ID))
			return nil, err
		}
		h.byID[m.ID] = m

		for _, fn := range m.Functions {
			if owner, exists := h.funcByPlugin[fn]; exists && owner != m.ID {
				err := fmt.Errorf("plugin host: function %q registered by both %q and %q", fn, owner, m.ID)
				logHostValidation("host.function_collision", err,
					slog.String("plugin", m.ID), slog.String("function", fn), slog.String("owner", owner))
				return nil, err
			}
			h.funcByPlugin[fn] = m.ID
		}
		for _, route := range manifestRoutes(m) {
			key := NormalizeRouteShape(route)
			if owner, exists := h.routeByPlugin[key]; exists && owner != m.ID {
				err := fmt.Errorf("plugin host: route %q registered by both %q and %q", route, owner, m.ID)
				logHostValidation("host.route_collision", err,
					slog.String("plugin", m.ID), slog.String("route", route), slog.String("owner", owner))
				return nil, err
			}
			h.routeByPlugin[key] = m.ID
		}
		for _, e := range m.Entities {
			key := normalizeEntityKey(e.Name)
			if owner, exists := h.entityByPlugin[key]; exists && owner != m.ID {
				err := fmt.Errorf("plugin host: entity %q registered by both %q and %q", e.Name, owner, m.ID)
				logHostValidation("host.entity_collision", err,
					slog.String("plugin", m.ID), slog.String("entity", e.Name), slog.String("owner", owner))
				return nil, err
			}
			h.entityByPlugin[key] = m.ID
		}
	}

	// Index capability providers; a capability may be provided by at most one
	for _, m := range ms {
		for _, c := range m.Provides {
			if owner, exists := h.provider[c]; exists {
				err := fmt.Errorf("plugin host: capability %q provided by both %q and %q", c, owner, m.ID)
				logHostValidation("host.capability_collision", err,
					slog.String("plugin", m.ID), slog.String("capability", string(c)), slog.String("owner", owner))
				return nil, err
			}
			h.provider[c] = m.ID
		}
	}

	// Validate Conflicts: reject boot if two mutually-exclusive plugins are both present.
	for _, m := range ms {
		for _, conflictID := range m.Conflicts {
			if _, present := h.byID[conflictID]; present {
				err := fmt.Errorf("plugin host: %q and %q are mutually exclusive (Conflicts declaration)", m.ID, conflictID)
				logHostValidation("host.conflict", err,
					slog.String("plugin", m.ID), slog.String("conflict", conflictID))
				return nil, err
			}
		}
	}

	// Validate dependencies and required capabilities exist.
	for _, m := range ms {
		for _, dep := range m.DependsOn {
			if depM, ok := h.byID[dep]; ok {
				// Enforce the declared minimum version. Validate() guarantees the
				// version string is non-empty semver when the key is present.
				if min, want := m.DependsOnVersion[dep]; want {
					if compareSemver(depM.Version, min) < 0 {
						err := fmt.Errorf(
							"plugin %q: requires %q >= %s but found %s",
							m.ID, dep, min, depM.Version,
						)
						logHostValidation("host.dependency_version", err,
							slog.String("plugin", m.ID), slog.String("dependency", dep))
						return nil, err
					}
				}
				continue
			}
			err := fmt.Errorf("plugin %q: depends on unknown plugin %q", m.ID, dep)
			logHostValidation("host.dependency_missing", err,
				slog.String("plugin", m.ID), slog.String("dependency", dep))
			return nil, err
		}
		for _, req := range m.Requires {
			if _, ok := h.provider[req]; ok {
				continue
			}
			err := fmt.Errorf("plugin %q: requires capability %q which no plugin provides", m.ID, req)
			logHostValidation("host.capability_unsatisfied", err,
				slog.String("plugin", m.ID), slog.String("capability", string(req)))
			return nil, err
		}
		for _, use := range m.Uses {
			if _, ok := h.provider[use]; !ok && !plugincaps.IsKnownCapability(string(use)) {
				err := fmt.Errorf("plugin %q: uses capability %q which no plugin provides", m.ID, use)
				logHostValidation("host.capability_unsatisfied", err,
					slog.String("plugin", m.ID), slog.String("capability", string(use)))
				return nil, err
			}
		}
	}
	order, err := topoSort(h.byID, h.provider)
	if err != nil {
		logHostValidation("host.dependency_cycle", err)
		return nil, err
	}
	h.order = order
	return h, nil
}
