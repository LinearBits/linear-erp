package repository

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestUserRoleEffectiveAtRejectsNonEffectiveAssignments(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name string
		row  map[string]any
		want bool
	}{
		{name: "active", row: map[string]any{"is_active": true, "status": "active"}, want: true},
		{name: "inactive flag", row: map[string]any{"is_active": false, "status": "active"}},
		{name: "pending", row: map[string]any{"is_active": true, "status": "pending"}},
		{name: "rejected", row: map[string]any{"is_active": true, "status": "rejected"}},
		{name: "future", row: map[string]any{"is_active": true, "status": "active", "valid_from": now.Add(time.Minute)}},
		{name: "expired", row: map[string]any{"is_active": true, "status": "active", "expires_at": now.Add(-time.Minute)}},
		{name: "malformed start fails closed", row: map[string]any{"is_active": true, "status": "active", "valid_from": "bad"}},
		{name: "inside window", row: map[string]any{
			"is_active": true, "status": "active", "valid_from": now.Add(-time.Minute), "expires_at": now.Add(time.Minute),
		}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UserRoleEffectiveAt(tt.row, now); got != tt.want {
				t.Fatalf("effective=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestSelectEffectiveUserRoleLandsWhereThePersonManages(t *testing.T) {
	now := time.Now().UTC()
	row := func(id, company, role string, isDefault bool) map[string]any {
		return map[string]any{
			"id": id, "company_id": company, "role_type": role, "tenant_id": "t1",
			"is_default": isDefault, "is_active": true, "status": "active",
		}
	}
	// Cashier by default in one company, manager in another: the session
	// starts as the manager, in the company they manage.
	best, company := SelectEffectiveUserRole([]map[string]any{
		row("a", "alex", "cashier", true),
		row("b", "cairo", "manager", false),
	}, tenant.Scope{TenantID: "t1"}, now)
	if company != "cairo" || best["role_type"] != "manager" {
		t.Fatalf("landed in %q as %v, want cairo as manager", company, best["role_type"])
	}
	// Equal roles: the default assignment decides.
	_, company = SelectEffectiveUserRole([]map[string]any{
		row("a", "alex", "cashier", false),
		row("b", "cairo", "cashier", true),
	}, tenant.Scope{TenantID: "t1"}, now)
	if company != "cairo" {
		t.Fatalf("landed in %q, want the default company cairo", company)
	}
	// A session that names its company keeps it.
	best, company = SelectEffectiveUserRole([]map[string]any{
		row("a", "alex", "cashier", true),
		row("b", "cairo", "manager", false),
	}, tenant.Scope{TenantID: "t1", CompanyID: "alex"}, now)
	if company != "alex" || best["role_type"] != "cashier" {
		t.Fatalf("scoped session moved to %q as %v", company, best["role_type"])
	}
}
