package entitypolicy

import "testing"

func TestRegister_MergesListMaxPageSize(t *testing.T) {
	const entity = "registry_merge_page_entity"
	Register(entity, Behavior{
		TenantScoped:      true,
		ListMaxPageSize:   250,
		AllowedSortFields: []string{"created_at"},
	})
	Register(entity, Behavior{
		CompanyScoped: true,
		// Re-register without caps — merge should preserve prior limits.
	})
	if max := MaxListPageSize(entity); max != 250 {
		t.Fatalf("ListMaxPageSize = %d, want 250", max)
	}
	fields := AllowedSortFields(entity)
	if len(fields) != 1 || fields[0] != "created_at" {
		t.Fatalf("sort fields not preserved: %#v", fields)
	}
}

func TestGetBehavior_UnknownEntityDefaults(t *testing.T) {
	b := GetBehavior("totally_unknown_entity_xyz")
	if !b.TenantScoped || !b.CompanyScoped {
		t.Fatalf("unknown entity should default to scoped: %+v", b)
	}
}

func TestRegistryPredicateHelpers(t *testing.T) {
	const entity = "registry_predicate_entity"
	Register(entity, Behavior{
		TenantScoped:         true,
		CompanyScoped:        true,
		Global:               true,
		GlobalWriteProtected: true,
		Archivable:           true,
		Voidable:             true,
		SoftDeletable:        true,
		DefaultActive:        true,
	})
	if !IsGlobal(entity) || !IsGlobalWriteProtected(entity) {
		t.Fatal("global flags")
	}
	if !IsArchivable(entity) || !IsVoidable(entity) || !IsSoftDeletable(entity) {
		t.Fatal("lifecycle flags")
	}
	if !ShouldDefaultActive(entity) {
		t.Fatal("default active")
	}
}
