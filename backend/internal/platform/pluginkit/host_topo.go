package pluginkit

import (
	"fmt"
	"sort"
	"strings"
)

// topoSort returns plugin IDs ordered so that every dependency precedes its
// dependents. It is deterministic (dependencies visited in sorted order) and
// reports the first cycle it detects.
func topoSort(byID map[string]Manifest, providerIndex map[Capability]string) ([]string, error) {
	const (
		white = 0 // unvisited
		gray  = 1 // on the current DFS stack
		black = 2 // done
	)
	color := make(map[string]int, len(byID))
	order := make([]string, 0, len(byID))

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var visit func(id string, path []string) error
	visit = func(id string, path []string) error {
		switch color[id] {
		case black:
			return nil
		case gray:
			return fmt.Errorf("plugin host: dependency cycle: %s -> %s", strings.Join(path, " -> "), id)
		}
		color[id] = gray
		m := byID[id]
		deps := append([]string(nil), m.DependsOn...)
		for _, req := range m.Requires {
			if providerID, ok := providerIndex[req]; ok && providerID != id {
				if !capabilityEdgeWouldCycle(id, providerID, byID, providerIndex) {
					deps = append(deps, providerID)
				}
			}
		}
		sort.Strings(deps)
		for _, dep := range deps {
			if err := visit(dep, append(path, id)); err != nil {
				return err
			}
		}
		color[id] = black
		order = append(order, id)
		return nil
	}

	for _, id := range ids {
		if err := visit(id, nil); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// capabilityEdgeWouldCycle reports whether ordering provider before consumer would
// close a loop through either explicit plugin dependencies or capability providers.
func capabilityEdgeWouldCycle(consumer, provider string, byID map[string]Manifest, providerIndex map[Capability]string) bool {
	seen := make(map[string]struct{})
	var visit func(pid string) bool
	visit = func(pid string) bool {
		if pid == consumer {
			return true
		}
		if _, ok := seen[pid]; ok {
			return false
		}
		seen[pid] = struct{}{}
		m, ok := byID[pid]
		if !ok {
			return false
		}
		for _, dep := range m.DependsOn {
			if visit(dep) {
				return true
			}
		}
		for _, req := range m.Requires {
			next, ok := providerIndex[req]
			if !ok || next == pid {
				continue
			}
			if visit(next) {
				return true
			}
		}
		return false
	}
	return visit(provider)
}

// EntityOwner returns the plugin ID that declares the given business entity, so
// the generic /entities CRUD API can be gated by plugin enablement. The lookup
// is normalization-insensitive (lowercase, '_'/'-' stripped) to match the entity
// keys the CRUD/metadata layer resolves with, so "TipPool", "tip_pool" and
// "tippool" all resolve to the same owner. Returns false for an unowned entity
// (e.g. a core/legacy entity not declared by any plugin manifest), which callers
// treat as "not plugin-gated".
func (h *Host) EntityOwner(name string) (string, bool) {
	if h.entityByPlugin == nil {
		return "", false
	}
	id, ok := h.entityByPlugin[normalizeEntityKey(name)]
	return id, ok
}

// normalizeEntityKey mirrors entitypolicy.NormalizeEntity (lowercase, trimmed,
// '_' and '-' removed) without importing that package, keeping the plugin host
// dependency-free.
func normalizeEntityKey(name string) string {
	k := strings.ToLower(strings.TrimSpace(name))
	k = strings.ReplaceAll(k, "_", "")
	k = strings.ReplaceAll(k, "-", "")
	return k
}

// FunctionOwner returns the plugin ID that registers the given function name.
func (h *Host) FunctionOwner(fnName string) (string, bool) {
	if h.funcByPlugin == nil {
		return "", false
	}
	id, ok := h.funcByPlugin[fnName]
	return id, ok
}
