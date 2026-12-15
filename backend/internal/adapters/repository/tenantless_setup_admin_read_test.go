package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRestrictTenantlessSetupAdminReads(t *testing.T) {
	setup := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "setup_admin"})
	cases := map[string]string{"User": "id", "UserRole": "auth_user_id", "UserSession": "user_id", "Tenant": "created_by_id"}
	for entity, col := range cases {
		got := restrictTenantlessSetupAdminReads(setup, entity, map[string]any{"status": "active"})
		if got[col] != "u1" || got["status"] != "active" {
			t.Fatalf("%s: filters = %v, want %s=u1", entity, got, col)
		}
	}
	withTenant := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "setup_admin"})
	if got := restrictTenantlessSetupAdminReads(withTenant, "User", map[string]any{}); len(got) != 0 {
		t.Fatalf("tenant-scoped setup_admin must be unaffected: %v", got)
	}
	admin := tenant.WithScope(context.Background(), tenant.Scope{UserID: "p1", Role: "platform_admin"})
	if got := restrictTenantlessSetupAdminReads(admin, "User", nil); got != nil {
		t.Fatalf("platform admin must be unaffected: %v", got)
	}
}

func TestBuildIDScopeWhere_TenantlessSetupAdminPinsOwner(t *testing.T) {
	id := "00000000-0000-4000-8000-00000000000a"
	scope := tenant.Scope{UserID: "u1", Role: "setup_admin"}
	where, args, err := buildIDScopeWhere("Tenant", id, scope, scopeWhereOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "created_by_id") {
		t.Fatalf("Tenant where = %q, want created_by_id pin", where)
	}
	if len(args) < 2 || args[len(args)-1] != "u1" {
		t.Fatalf("Tenant args = %v, want owner u1", args)
	}

	where, args, err = buildIDScopeWhere("UserSession", id, scope, scopeWhereOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "user_id") {
		t.Fatalf("UserSession where = %q, want user_id pin", where)
	}
	if len(args) < 2 || args[len(args)-1] != "u1" {
		t.Fatalf("UserSession args = %v, want owner u1", args)
	}
}

func TestBuildIDScopeWhere_TenantlessSetupAdminDoesNotPinForeignEntity(t *testing.T) {
	id := "00000000-0000-4000-8000-00000000000a"
	scope := tenant.Scope{TenantID: "t1", UserID: "u1", Role: "setup_admin"}
	where, _, err := buildIDScopeWhere("Tenant", id, scope, scopeWhereOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(where, "created_by_id") {
		t.Fatalf("tenant-scoped setup_admin must not pin owner: %q", where)
	}
}
