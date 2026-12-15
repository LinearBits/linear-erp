package postgres

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEntityStoreScopeHelpers(t *testing.T) {
	if tableRequiresTenantScope("users") {
		t.Fatal("users are not tenant scoped")
	}
	if !tableRequiresCompanyScope("products") {
		t.Fatal("products are company scoped")
	}
	if got := normalizeWhereClause("id = $1"); got != "WHERE id = $1" {
		t.Fatalf("where = %q", got)
	}
}

func TestBuildIDScopeWhere_OwnerColumn(t *testing.T) {
	id := "00000000-0000-4000-8000-00000000000a"
	where, args, err := BuildIDScopeWhere(id, tenant.Scope{}, EntityScopeBehavior{}, IDScopeWhereOptions{
		OwnerColumn: "created_by_id",
		OwnerID:     "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "created_by_id") {
		t.Fatalf("where = %q", where)
	}
	if len(args) != 2 || args[1] != "u1" {
		t.Fatalf("args = %v", args)
	}
}

func TestBuildIDScopeWhere_RejectsUnsafeOwnerColumn(t *testing.T) {
	id := "00000000-0000-4000-8000-00000000000a"
	_, _, err := BuildIDScopeWhere(id, tenant.Scope{}, EntityScopeBehavior{}, IDScopeWhereOptions{
		OwnerColumn: "id;drop table tenants",
		OwnerID:     "u1",
	})
	if err == nil {
		t.Fatal("expected invalid owner column")
	}
}

func TestBuildIDScopeWhere_GlobalCatalogReadDoesNotExpandWriteScope(t *testing.T) {
	id := "00000000-0000-4000-8000-00000000000a"
	scope := tenant.Scope{TenantID: "00000000-0000-4000-8000-00000000000b", CompanyID: "company-a"}
	behavior := EntityScopeBehavior{TenantScoped: true, CompanyScoped: true, IncludesNullTenantRows: true}

	readWhere, _, err := BuildIDScopeWhere(id, scope, behavior, IDScopeWhereOptions{IncludeGlobalRows: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readWhere, "tenant_id IS NULL AND company_id IS NULL") {
		t.Fatalf("global catalog row excluded from read: %q", readWhere)
	}

	writeWhere, _, err := BuildIDScopeWhere(id, scope, behavior, IDScopeWhereOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(writeWhere, "company_id IS NULL") {
		t.Fatalf("global catalog row included in write scope: %q", writeWhere)
	}
}
