package apikeyshttp

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRequireTenantWideForUnscopedCompany(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		scope   tenant.Scope
		allowed bool
	}{
		{"scoped company_admin", tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "company_admin"}, true},
		{"unscoped company_admin refused", tenant.Scope{TenantID: "t1", Role: "company_admin"}, false},
		{"unscoped manager refused", tenant.Scope{TenantID: "t1", Role: "manager"}, false},
		{"unscoped tenant_admin allowed", tenant.Scope{TenantID: "t1", Role: "tenant_admin"}, true},
		{"unscoped owner allowed", tenant.Scope{TenantID: "t1", Role: "owner"}, true},
		{"platform_admin allowed", tenant.Scope{Role: "platform_admin"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireTenantWideForUnscopedCompany(tc.scope)
			if tc.allowed && err != nil {
				t.Fatalf("expected allowed, got %v", err)
			}
			if !tc.allowed && err == nil {
				t.Fatalf("expected forbidden for %+v", tc.scope)
			}
		})
	}
}
