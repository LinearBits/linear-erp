package entitypolicy

import (
	"sort"
	"sync"
)

var supportMu sync.RWMutex

// RegisterEntitySupport dynamically registers support state for an entity.
func RegisterEntitySupport(entity string, state SupportState) {
	key := NormalizeRegistryKey(entity)
	supportMu.Lock()
	defer supportMu.Unlock()
	entitySupportRegistry[key] = state
}

// UnregisterEntitySupport removes an entity's support state; tests use it to
// drop temporary entities so later registry-drift checks stay accurate.
func UnregisterEntitySupport(entity string) {
	key := NormalizeRegistryKey(entity)
	supportMu.Lock()
	defer supportMu.Unlock()
	delete(entitySupportRegistry, key)
}

// NormalizeRegistryKey matches entity/function name normalization used in list routes and repository keys.
func NormalizeRegistryKey(s string) string {
	return NormalizeEntity(s)
}

// RegisteredEntityNames returns sorted canonical entity keys from the support registry.
func RegisteredEntityNames() []string {
	supportMu.RLock()
	defer supportMu.RUnlock()
	names := make([]string, 0, len(entitySupportRegistry))
	for k := range entitySupportRegistry {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

type SupportState string

const (
	SupportImplemented SupportState = "implemented"
	// SupportPlanned is the state of a name no module registers (unknown).
	SupportPlanned SupportState = "not_implemented_yet"
)

// entitySupportRegistry is filled from plugin manifests by entitywire.
var entitySupportRegistry = map[string]SupportState{}

// EntitySupportStatePublic exposes the entity support state for external tests.
func EntitySupportStatePublic(entity string) string {
	return string(entitySupportState(entity))
}

// EntitySupportStateInternal exposes the entity support state as SupportState type.
func EntitySupportStateInternal(entity string) SupportState {
	return entitySupportState(entity)
}

// EntityExportSupported is true when the entity appears in the canonical support registry
// (single source of truth for "known" entities used by export and entity handlers).
func EntityExportSupported(entityName string) bool {
	key := NormalizeEntity(entityName)
	supportMu.RLock()
	defer supportMu.RUnlock()
	_, ok := entitySupportRegistry[key]
	return ok
}

func entitySupportState(entity string) SupportState {
	key := NormalizeEntity(NormalizeRegistryKey(entity))
	supportMu.RLock()
	defer supportMu.RUnlock()
	if state, ok := entitySupportRegistry[key]; ok {
		return state
	}
	return SupportPlanned
}
