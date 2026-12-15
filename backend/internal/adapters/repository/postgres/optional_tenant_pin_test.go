package postgres

import "testing"

// A by-id read of a company, user, role assignment or audit row that names a
// tenant must be pinned to it. These tables do not require a tenant (operators
// and jobs read across tenants), which used to mean the tenant argument was
// dropped and only row-level security held, and that is off for those callers.
func TestPinsTenant(t *testing.T) {
	for _, table := range []string{"companies", "users", "user_roles", "audit_logs"} {
		if ScopePolicyForTable(table).TenantScoped {
			t.Fatalf("%s is expected to be optional-tenant", table)
		}
		if !pinsTenant(table, false, "tenant-a") {
			t.Errorf("%s: a named tenant must be in the predicate", table)
		}
		if pinsTenant(table, false, "") || pinsTenant(table, false, "  ") {
			t.Errorf("%s: a cross-tenant caller (no tenant) keeps reading by id alone", table)
		}
	}
	for _, table := range []string{"tenants", "modules"} {
		if pinsTenant(table, false, "tenant-a") {
			t.Errorf("%s has no tenant_id column to pin", table)
		}
	}
	if !pinsTenant("invoices", true, "") {
		t.Error("a tenant-scoped table always pins")
	}
}
