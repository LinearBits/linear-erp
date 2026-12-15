package repository

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestValidatePayloadScopeMatch(t *testing.T) {
	err := validatePayloadScopeMatch("product", map[string]any{"tenant_id": "other"}, tenant.Scope{TenantID: "t1"})
	if err == nil {
		t.Fatal("expected tenant mismatch")
	}
	if err := validatePayloadScopeMatch("product", map[string]any{"tenant_id": "t1"}, tenant.Scope{TenantID: "t1"}); err != nil {
		t.Fatal(err)
	}
	if !shouldStampGlobalEntityTenant("cashtransactionreason", tenant.Scope{TenantID: "t1"}, true) {
		t.Fatal("expected tenant stamp")
	}
	if shouldStampGlobalEntityTenant("cashtransactionreason", tenant.Scope{TenantID: "t1", Role: "platform_admin"}, true) {
		t.Fatal("super admin should not stamp")
	}
	if payloadAllowsSoftRestore(map[string]any{"deleted_at": nil, "name": "x"}, []string{"deleted_at", "name"}) {
		t.Fatal("extra field blocks restore")
	}
	if !payloadAllowsSoftRestore(map[string]any{"deleted_at": nil}, []string{"deleted_at", "updated_at"}) {
		t.Fatal("expected restore")
	}
	where, args := appendScopedEntityWhere("id = $1", []any{"id1"}, "platformlogictemplate", tenant.Scope{}, true)
	if !strings.Contains(where, "deleted_at IS NULL") || strings.Contains(where, "tenant_id") {
		t.Fatal(where)
	}
	where, args = appendScopedEntityWhere("id = $1", args[:1], "wave45entity", tenant.Scope{TenantID: "t1", CompanyID: "c1"}, false)
	if strings.Contains(where, "deleted_at") || !strings.Contains(where, "tenant_id = $2") || !strings.Contains(where, "company_id = $3") {
		t.Fatal(where)
	}
	if len(args) != 3 || args[1] != "t1" || args[2] != "c1" {
		t.Fatal(args)
	}
	where, _ = appendScopedEntityWhere("id = $1", []any{"id1"}, "user", tenant.Scope{TenantID: "t1"}, false)
	if strings.Contains(where, "tenant_id IS NULL") || !strings.Contains(where, "tenant_id = $2") || strings.Contains(where, "deleted_at") {
		t.Fatal(where)
	}
	// A global entity's platform-seeded rows (tenant_id IS NULL) are listed to
	// every tenant but an update never reaches them.
	where, _ = appendScopedEntityWhere("id = $1", []any{"id1"}, "cashtransactionreason", tenant.Scope{TenantID: "t1"}, false)
	if strings.Contains(where, "tenant_id IS NULL") || !strings.Contains(where, "tenant_id = $2") {
		t.Fatal(where)
	}
}

// Platform-seeded rows of a global entity (tenant_id IS NULL: currencies,
// system roles, units...) are read by every tenant and written by none, even by
// a caller with a tenant and no company in scope (an onboarding setup_admin).
func TestGlobalEntityWritesStayOnTheCallersTenant(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	for _, scope := range []tenant.Scope{
		{TenantID: "t1", Role: "setup_admin"},
		{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"},
	} {
		write, _, err := buildIDScopeWhere("cashtransactionreason", id, scope, scopeWhereOpts{})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(write, "tenant_id IS NULL") || !strings.Contains(write, "tenant_id = $2") {
			t.Fatalf("a by-id write (archive, void, delete) reaches platform rows for %+v: %q", scope, write)
		}
		read, _, err := buildIDScopeWhere("cashtransactionreason", id, scope, scopeWhereOpts{IncludeGlobalRows: true, Read: true})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(read, "tenant_id IS NULL") {
			t.Fatalf("a read still sees platform rows for %+v: %q", scope, read)
		}
	}
}

// The tenants table has no tenant_id, so a tenant's caller is held to its own
// row by id: on every by-id write, as lists already are. A read by id is left
// to its caller (sign-in reads the tenant it is about to enter).
func TestTenantRowWritesArePinnedToTheCallersTenant(t *testing.T) {
	const own, other = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	admin := tenant.Scope{TenantID: own, Role: "tenant_admin"}

	where, args, err := buildIDScopeWhere("tenant", other, admin, scopeWhereOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "id = $1") || !strings.HasSuffix(where, "AND id = $2") || len(args) != 2 || args[0] != other || args[1] != own {
		t.Fatalf("a by-id write must also match the caller's tenant: %q %v", where, args)
	}
	where, args = appendScopedEntityWhere("id = $1", []any{other}, "tenant", admin, false)
	if !strings.HasSuffix(where, "AND id = $2") || len(args) != 2 || args[1] != own {
		t.Fatalf("an update must also match the caller's tenant: %q %v", where, args)
	}

	where, args, err = buildIDScopeWhere("tenant", other, admin, scopeWhereOpts{Read: true})
	if err != nil || strings.Count(where, "id = $") != 1 || len(args) != 1 {
		t.Fatalf("a read by id is not pinned here: %q %v %v", where, args, err)
	}
	operator := tenant.Scope{TenantID: own, Role: "platform_admin"}
	if where, args, err = buildIDScopeWhere("tenant", other, operator, scopeWhereOpts{}); err != nil || strings.Count(where, "id = $") != 1 || len(args) != 1 {
		t.Fatalf("a platform operator reaches every tenant: %q %v %v", where, args, err)
	}
	if where, _ = appendScopedEntityWhere("id = $1", []any{"p1"}, "product", tenant.Scope{TenantID: own, CompanyID: "c1"}, false); strings.Count(where, "id = $") != 3 {
		// id, tenant_id and company_id: no extra id pin on other entities.
		t.Fatalf("other entities keep their scope: %q", where)
	}
}
