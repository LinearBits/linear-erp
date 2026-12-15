package entitypolicy

import "testing"

func TestIncludesNullTenantRows_identityEntitiesStayTenantExact(t *testing.T) {
	t.Parallel()
	for _, entity := range []string{"user", "User", "user_role", "UserRole"} {
		if IncludesNullTenantRows(entity) {
			t.Fatalf("%q must not include NULL tenant rows for tenant-scoped reads", entity)
		}
	}
}

func TestIncludesNullTenantRows_sharedCatalogEntitiesIncludeNull(t *testing.T) {
	t.Parallel()
	// Platform-seeded lookup rows (tenant_id IS NULL) must remain visible to tenants.
	if !IncludesNullTenantRows("cashtransactionreason") {
		t.Fatal("expected cash transaction reasons to include NULL tenant rows")
	}
	if !IncludesNullTenantRows("module") {
		t.Fatal("expected module catalog to include NULL tenant rows")
	}
	if !IncludesNullTenantRows("unitofmeasure") || !IsGlobalWriteProtected("unitofmeasure") {
		t.Fatal("units must expose platform rows and protect them from tenant writes")
	}
	for _, entity := range []string{"roletemplate", "tasktemplate"} {
		if !IncludesNullTenantRows(entity) || !IsGlobalWriteProtected(entity) {
			t.Fatalf("%s must expose platform rows and protect them from tenant writes", entity)
		}
	}
}
