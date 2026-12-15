package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A page on a store host calls the API on another host: the X-Tenant-Hint it
// sends names the store for signup, without becoming the request's tenant.
func TestHostTenantMiddleware_KeepsSignupHintWhenHostNamesNoTenant(t *testing.T) {
	var gotHint, gotTenant, gotMode string
	handler := HostTenantMiddleware(&stubHostSystemService{}, "linearbits.com")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			gotHint, gotTenant, gotMode = tenant.SignupHintFromContext(r.Context()), scope.TenantID, scope.SignupMode
		}),
	)
	for _, host := range []string{"127.0.0.1:8201", "api.linearbits.com", "linearbits.com"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/publicRegisterCustomer", nil)
		req.Host = host
		req.Header.Set("X-Tenant-Hint", " Noor ")
		handler.ServeHTTP(httptest.NewRecorder(), req)
		if gotHint != "noor" || gotTenant != "" || gotMode != tenant.SignupModeTenantBootstrap {
			t.Errorf("%s: hint=%q tenant=%q mode=%q, want noor, no tenant, bootstrap", host, gotHint, gotTenant, gotMode)
		}
	}
}

func TestHostTenantMiddleware_IgnoresSignupHintOnAStoreHost(t *testing.T) {
	var gotHint string
	handler := HostTenantMiddleware(&stubHostSystemService{
		tenantsByHost: map[string]map[string]any{"hintstore": {"id": "tenant-hintstore"}},
	}, "linearbits.com")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHint = tenant.SignupHintFromContext(r.Context())
		}),
	)
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Host = "hintstore.linearbits.com"
	req.Header.Set("X-Tenant-Hint", "other")
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if gotHint != "" {
		t.Fatalf("hint on a store host = %q, want none (the host names the store)", gotHint)
	}
}
