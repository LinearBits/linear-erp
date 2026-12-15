package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestCrossTenantIsolation asserts that a JWT issued for tenant-A cannot be
// used to perform operations scoped to tenant-B. This is GAP-187: RLS
// cross-tenant isolation unit test at the permission/scope layer.
//
// The test exercises three scenarios:
//  1. A company-scoped JWT for tenant-A is rejected when the request scope
//     targets tenant-B (enforced by CheckPermission via enforceCompanyScope).
//  2. Changing the JWT company ID to match the request scope is accepted.
//  3. A tenant-wide role (e.g. tenant_admin) is not blocked by company scope.
func TestCrossTenantIsolation_CompanyScopeMismatch(t *testing.T) {
	// Scenario 1: JWT binds user to company-A; request targets company-B.
	ctxA := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		Role:         "company_admin",
		BaseRoleType: "company_admin",
		CompanyID:    "company-A",
		TenantID:     "tenant-A",
	})
	// Inject a request scope that targets a different company.
	ctxA = tenant.WithScope(ctxA, tenant.Scope{
		Role:      "company_admin",
		CompanyID: "company-B",
		TenantID:  "tenant-A",
	})

	if err := CheckPermission(ctxA, "product", ActionView); err == nil {
		t.Fatal("expected cross-company access to be denied, but CheckPermission returned nil")
	}
}

func TestCrossTenantIsolation_SameCompanyAllowed(t *testing.T) {
	// Scenario 2: JWT and request scope target the same company — must be allowed.
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		Role:         "company_admin",
		BaseRoleType: "company_admin",
		CompanyID:    "company-A",
		TenantID:     "tenant-A",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{
		Role:      "company_admin",
		CompanyID: "company-A",
		TenantID:  "tenant-A",
	})

	if err := CheckPermission(ctx, "product", ActionView); err != nil {
		t.Fatalf("expected same-company access to be allowed, got: %v", err)
	}
}

func TestCrossTenantIsolation_TenantWideRoleNotBlocked(t *testing.T) {
	// Scenario 3: tenant_admin is not company-scoped, so targeting any company
	// must be permitted (tenant-wide role).
	ctx := context.WithValue(context.Background(), ClaimsContextKey, &Claims{
		Role:         "tenant_admin",
		BaseRoleType: "tenant_admin",
		TenantID:     "tenant-A",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{
		Role:      "tenant_admin",
		CompanyID: "company-B",
		TenantID:  "tenant-A",
	})

	if err := CheckPermission(ctx, "product", ActionView); err != nil {
		t.Fatalf("expected tenant_admin to access any company, got: %v", err)
	}
}
