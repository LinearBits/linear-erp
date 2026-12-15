package entitypolicy

import (
	"fmt"
	"sort"
)

// RegisteredBehaviorNames returns the sorted canonical entity keys that have a
// registered Behavior in the central entity registry.
func RegisteredBehaviorNames() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	names := make([]string, 0, len(entityRegistry))
	for k := range entityRegistry {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// HasBehavior reports whether the entity has an explicitly registered Behavior
// (as opposed to falling back to the default tenant+company scoping).
func HasBehavior(entity string) bool {
	key := NormalizeEntity(entity)
	registryMu.RLock()
	_, ok := entityRegistry[key]
	registryMu.RUnlock()
	return ok
}

// ReconcileRegistries cross-checks the three parallel entity registries to catch
// silent drift: every Implemented entity in the support registry must have a
// registered Behavior and a backing table definition (looked up via hasTable),
// and every entity with a registered Behavior must have a known support state.
//
// hasTable is injected (rather than importing entityregistry, which depends on
// this package) so the check stays free of import cycles and is unit-testable.
// It returns a sorted list of human-readable divergence descriptions; an empty
// slice means the registries are consistent.
func ReconcileRegistries(hasTable func(entity string) bool) []string {
	return ReconcileRegistriesWithFilter(hasTable, nil)
}

// ReconcileRegistriesWithFilter cross-checks entity registries like
// ReconcileRegistries, allowing selective-suite builds to exclude compiled-out
// built-in init defaults via ignoreInitDefault.
func ReconcileRegistriesWithFilter(hasTable func(entity string) bool, ignoreInitDefault func(entity string) bool) []string {
	var problems []string

	// Implemented support entries must have a Behavior and a table.
	for _, name := range RegisteredEntityNames() {
		if entitySupportState(name) != SupportImplemented {
			continue
		}
		if !HasBehavior(name) {
			problems = append(problems, fmt.Sprintf(
				"entity %q is marked %s in the support registry but has no registered Behavior",
				name, SupportImplemented,
			))
		}
		if hasTable != nil && !hasTable(name) {
			problems = append(problems, fmt.Sprintf(
				"entity %q is marked %s in the support registry but has no entityregistry table definition",
				name, SupportImplemented,
			))
		}
	}

	// Every entity with a Behavior must have a known support state.
	for _, name := range RegisteredBehaviorNames() {
		if entitySupportState(name) == SupportPlanned {
			if ignoreInitDefault != nil && IsInitDefault(name) && ignoreInitDefault(name) {
				continue
			}
			problems = append(problems, fmt.Sprintf(
				"entity %q has a registered Behavior but no support state (resolves to %s and would be rejected)",
				name, SupportPlanned,
			))
		}
	}

	sort.Strings(problems)
	return problems
}
