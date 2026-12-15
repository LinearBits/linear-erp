package pluginkit

import (
	"testing"
)

func TestBuild_CoreSetsProductionCatalogStatus(t *testing.T) {
	m := New("test-core").Title("Test").Core().Build()
	if m.CatalogStatus != "production" {
		t.Fatalf("expected catalogStatus production for core plugin, got %q", m.CatalogStatus)
	}
}

func TestBuild_NonCoreLeavesCatalogStatusEmpty(t *testing.T) {
	m := New("test-optional").Title("Test").Build()
	if m.CatalogStatus != "" {
		t.Fatalf("expected empty catalogStatus for non-core plugin, got %q", m.CatalogStatus)
	}
}

func TestManifestValidate_AllowsPlannedCatalogStatus(t *testing.T) {
	m := New("test_planned").Title("Test Planned").CatalogStatus("planned").Build()
	if err := m.Validate(); err != nil {
		t.Fatalf("expected planned catalogStatus to validate, got: %v", err)
	}
}

// A read-only entity refuses generic CRUD writes; its permissions stay what
// the manifest declares, because the domain functions that write it check them.
func TestWithEntityReadOnlyKeepsDeclaredPermissions(t *testing.T) {
	m := New("read_only").
		Perm("cashiersession", "view", "create", "edit").
		Entity("cashiersession", "cashier_sessions").
		WithEntityReadOnly().
		Build()
	if !m.Entities[0].ReadOnly {
		t.Fatal("entity was not marked read-only")
	}
	if len(m.Permissions) != 1 || len(m.Permissions[0].Actions) != 3 {
		t.Fatalf("read-only permissions = %#v", m.Permissions)
	}
}
