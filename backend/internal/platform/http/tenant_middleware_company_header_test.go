package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func scopeAfterTenantMiddleware(t *testing.T, claims *platformauth.Claims, hostTenant, companyHeader string) (tenant.Scope, int) {
	t.Helper()
	var got tenant.Scope
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = tenant.FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/functions/x", nil)
	ctx := req.Context()
	if hostTenant != "" {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: hostTenant})
	}
	if claims != nil {
		ctx = WithClaimsForTest(ctx, claims)
	}
	if companyHeader != "" {
		req.Header.Set("X-Company-ID", companyHeader)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req.WithContext(ctx))
	return got, rec.Code
}

// X-Company-ID names a company only inside a tenant. A caller with no tenant
// (anonymous on the main host, a signup owner before onboarding) used to get
// whatever company id it sent placed in its scope.
func TestCompanyHeaderNeedsATenant(t *testing.T) {
	const tenantA, companyA = "3fe04af4-c111-55e1-950d-90b8d9fd3534", "f9c7fd60-708e-4e6d-bdee-09bd3c460c6a"

	if scope, code := scopeAfterTenantMiddleware(t, nil, "", companyA); code != http.StatusNoContent || scope.CompanyID != "" {
		t.Fatalf("anonymous, no tenant: company=%q code=%d, want no company", scope.CompanyID, code)
	}
	setup := &platformauth.Claims{UserID: "u-owner", Role: "setup_admin"}
	if scope, code := scopeAfterTenantMiddleware(t, setup, "", companyA); code != http.StatusNoContent || scope.CompanyID != "" {
		t.Fatalf("signup owner without a tenant: company=%q code=%d, want no company", scope.CompanyID, code)
	}
	// Inside a tenant the header still selects the company (membership is
	// checked by the company-scope middleware that follows).
	if scope, _ := scopeAfterTenantMiddleware(t, nil, tenantA, companyA); scope.CompanyID != companyA || scope.TenantID != tenantA {
		t.Fatalf("anonymous on a tenant host: %+v", scope)
	}
	member := &platformauth.Claims{UserID: "u1", TenantID: tenantA, Role: "manager"}
	if scope, _ := scopeAfterTenantMiddleware(t, member, tenantA, companyA); scope.CompanyID != companyA {
		t.Fatalf("tenant user: %+v", scope)
	}
}
