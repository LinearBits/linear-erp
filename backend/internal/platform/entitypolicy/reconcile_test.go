package entitypolicy

import (
	"strings"
	"testing"
)

// TestReconcileRegistries_DetectsMissingBehavior asserts that an entity marked
// Implemented in the support registry but lacking a Behavior is reported.
func TestReconcileRegistries_DetectsMissingBehavior(t *testing.T) {
	const name = "reconcile_missing_behavior_entity"
	RegisterEntitySupport(name, SupportImplemented)

	problems := ReconcileRegistries(func(string) bool { return true })
	if !containsSubstr(problems, NormalizeEntity(name)) {
		t.Fatalf("expected drift report for %q with no Behavior; got %v", name, problems)
	}
}

// TestReconcileRegistries_DetectsMissingTable asserts that an Implemented entity
// with a Behavior but no backing table definition is reported.
func TestReconcileRegistries_DetectsMissingTable(t *testing.T) {
	const name = "reconcile_missing_table_entity"
	RegisterEntitySupport(name, SupportImplemented)
	Register(name, Behavior{TenantScoped: true, CompanyScoped: true})

	key := NormalizeEntity(name)
	problems := ReconcileRegistries(func(e string) bool { return NormalizeEntity(e) != key })
	if !containsSubstr(problems, "no entityregistry table definition") ||
		!containsSubstr(problems, key) {
		t.Fatalf("expected missing-table drift report for %q; got %v", name, problems)
	}
}

// TestReconcileRegistries_DetectsBehaviorWithoutSupport asserts that an entity
// with a Behavior but no support state (resolves to Planned) is reported.
func TestReconcileRegistries_DetectsBehaviorWithoutSupport(t *testing.T) {
	const name = "reconcile_behavior_without_support_entity"
	Register(name, Behavior{TenantScoped: true})

	problems := ReconcileRegistries(func(string) bool { return true })
	if !containsSubstr(problems, NormalizeEntity(name)) {
		t.Fatalf("expected drift report for %q with no support state; got %v", name, problems)
	}
}

func containsSubstr(items []string, sub string) bool {
	for _, it := range items {
		if strings.Contains(it, sub) {
			return true
		}
	}
	return false
}
