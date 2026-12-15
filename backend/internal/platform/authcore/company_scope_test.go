package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEnforceCompanyScope_SameCompany_Allowed(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "cashier",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c1", Role: "cashier"})

	if err := enforceCompanyScope(ctx, "cashier"); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestEnforceCompanyScope_DifferentCompany_Rejected(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "cashier",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c2", Role: "cashier"})

	err := enforceCompanyScope(ctx, "cashier")
	if err == nil {
		t.Fatal("expected hard rejection for company mismatch, got nil")
	}
	t.Logf("correctly rejected: %v", err)
}

func TestEnforceCompanyScope_TenantAdmin_Bypasses(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "", // tenant-level
		Role:      "tenant_admin",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c99", Role: "tenant_admin"})

	if err := enforceCompanyScope(ctx, "tenant_admin"); err != nil {
		t.Fatalf("tenant_admin should bypass company scope, got %v", err)
	}
}

func TestEnforceCompanyScope_PlatformAdmin_Bypasses(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "",
		Role:      "platform_admin",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c99", Role: "platform_admin"})

	if err := enforceCompanyScope(ctx, "platform_admin"); err != nil {
		t.Fatalf("platform_admin should bypass company scope, got %v", err)
	}
}

func TestEnforceCompanyScope_NoJWTCompany_Allowed(t *testing.T) {
	// Company-level role but JWT doesn't have company_id (tenant-level assignment)
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "",
		Role:      "manager",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c5", Role: "manager"})

	if err := enforceCompanyScope(ctx, "manager"); err != nil {
		t.Fatalf("no JWT company_id should allow access, got %v", err)
	}
}

func TestEnforceCompanyScope_NoScopeCompany_Allowed(t *testing.T) {
	// JWT has company but request doesn't target any company (tenant-level op)
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "cashier",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{Role: "cashier"})

	if err := enforceCompanyScope(ctx, "cashier"); err != nil {
		t.Fatalf("no scope company should allow (tenant-level op), got %v", err)
	}
}

func TestCheckPermission_CompanyMismatch_HardReject(t *testing.T) {
	// End-to-end: CheckPermission should hard-reject on company mismatch
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "manager",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c2", Role: "manager"})

	err := CheckPermission(ctx, "sale", ActionView)
	if err == nil {
		t.Fatal("expected CheckPermission to hard-reject for company mismatch")
	}
	t.Logf("correctly rejected: %v", err)
}

func TestCheckPermissionWithLimits_CompanyMismatch_HardReject(t *testing.T) {
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "manager",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c2", Role: "manager"})

	_, err := CheckPermissionWithLimits(ctx, "sale", ActionView)
	if err == nil {
		t.Fatal("expected CheckPermissionWithLimits to hard-reject for company mismatch")
	}
	t.Logf("correctly rejected: %v", err)
}

// TestIsTenantWideRole_ParityWithTenantAdmin asserts that every role treated as
// a full tenant authority by tenant.IsTenantAdminRole is also exempt from
// per-company hard rejection (company-scope exemption). This prevents the
// historical divergence where "owner" was a tenant admin everywhere except here.
func TestIsTenantWideRole_ParityWithTenantAdmin(t *testing.T) {
	roles := []string{
		"tenant_admin", "owner", "admin",
		"platform_admin",
	}
	for _, r := range roles {
		if !tenant.IsTenantAdminRole(r) {
			t.Fatalf("test precondition: tenant.IsTenantAdminRole(%q) should be true", r)
		}
		if !IsTenantWideRole(r) {
			t.Errorf("IsTenantWideRole(%q) = false, but role is a tenant admin (must be company-scope exempt)", r)
		}
	}
}

func TestEnforceCompanyScope_Owner_Bypasses(t *testing.T) {
	// Even if an owner token carries a company_id, owner is tenant-wide and must
	// not be hard-rejected for cross-company operations.
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		CompanyID: "c1",
		Role:      "owner",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{CompanyID: "c99", Role: "owner"})

	if err := enforceCompanyScope(ctx, "owner"); err != nil {
		t.Fatalf("owner should bypass company scope, got %v", err)
	}
}

func TestIsTenantWideRole(t *testing.T) {
	cases := []struct {
		role string
		want bool
	}{
		{"platform_admin", true},
		{"tenant_admin", true},
		{"owner", true},
		{"admin", true},
		{"setup_admin", true},
		{"company_admin", false},
		{"manager", false},
		{"cashier", false},
		{"viewer", false},
		{"custom", false},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			if got := IsTenantWideRole(tc.role); got != tc.want {
				t.Errorf("IsTenantWideRole(%q) = %v, want %v", tc.role, got, tc.want)
			}
		})
	}
}
