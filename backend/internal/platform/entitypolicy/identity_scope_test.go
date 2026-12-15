package entitypolicy

import "testing"

func TestIncludesNullTenantRows(t *testing.T) {
	t.Parallel()

	if IncludesNullTenantRows("user") || IncludesNullTenantRows("userrole") {
		t.Fatal("identity entities must not match tenant_id IS NULL for tenant callers")
	}
	if !IncludesNullTenantRows("cashtransactionreason") {
		t.Fatal("shared catalog entities should still include null-tenant rows")
	}
	if IncludesNullTenantRows("product") {
		t.Fatal("non-global entities should not include null-tenant rows")
	}
}
