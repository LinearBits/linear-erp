package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubAPIKeyVerifier struct {
	companyID string
	tenantID  string
	keyID     string
	err       error
}

func (s stubAPIKeyVerifier) Verify(_ context.Context, _ string) (VerifiedAPIKey, error) {
	if s.err != nil {
		return VerifiedAPIKey{}, s.err
	}
	return VerifiedAPIKey{CompanyID: s.companyID, TenantID: s.tenantID, KeyID: s.keyID, Scopes: []string{"read:inventory"}}, nil
}

func TestAPIKeyMiddleware_RejectsHostTenantMismatch(t *testing.T) {
	var reached bool
	handler := APIKeyMiddleware(stubAPIKeyVerifier{
		companyID: "co-1",
		tenantID:  "tenant-a",
		keyID:     "key-1",
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities", nil)
	req.Header.Set("Authorization", "Bearer lb_testkey123")
	ctx := tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-b"})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	if reached {
		t.Fatal("handler must not run on tenant host mismatch")
	}
}

func TestAPIKeyMiddleware_AllowsMatchingHostTenant(t *testing.T) {
	var claims *platformauth.Claims
	var scope tenant.Scope
	handler := APIKeyMiddleware(stubAPIKeyVerifier{
		companyID: "co-1",
		tenantID:  "tenant-a",
		keyID:     "key-1",
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims = UserFromContext(r.Context())
		scope = tenant.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities", nil)
	req.Header.Set("X-API-Key", "lb_testkey123")
	ctx := tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-a"})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if claims == nil || claims.TenantID != "tenant-a" || claims.CompanyID != "co-1" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if scope.TenantID != "tenant-a" || scope.CompanyID != "co-1" || scope.UserID != "apikey:key-1" ||
		scope.Role != "api_key" || scope.BaseRoleType != "api_key" {
		t.Fatalf("unexpected tenant scope: %+v", scope)
	}
}

func TestAPIKeyMiddleware_SetsTenantAndCompanyScope(t *testing.T) {
	var scope tenant.Scope
	handler := APIKeyMiddleware(stubAPIKeyVerifier{
		companyID: "co-1",
		tenantID:  "tenant-a",
		keyID:     "key-1",
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope = tenant.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities", nil)
	req.Header.Set("X-API-Key", "lb_testkey123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if scope.TenantID != "tenant-a" || scope.CompanyID != "co-1" {
		t.Fatalf("expected tenant+company scope propagation, got %+v", scope)
	}
}

func TestAPIKeyMiddleware_RejectsMissingVerifierScopeMetadata(t *testing.T) {
	tests := []struct {
		name      string
		companyID string
		tenantID  string
		keyID     string
	}{
		{name: "missing company", tenantID: "tenant-a", keyID: "key-1"},
		{name: "missing tenant", companyID: "co-1", keyID: "key-1"},
		{name: "missing key id", companyID: "co-1", tenantID: "tenant-a"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reached bool
			handler := APIKeyMiddleware(stubAPIKeyVerifier{
				companyID: tc.companyID,
				tenantID:  tc.tenantID,
				keyID:     tc.keyID,
			})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				reached = true
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/api/v1/entities", nil)
			req.Header.Set("Authorization", "Bearer lb_testkey123")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d body=%s", rec.Code, rec.Body.String())
			}
			if reached {
				t.Fatal("handler must not run with incomplete API key metadata")
			}
		})
	}
}

func TestAPIKeyCompanyScopeUsesVerifiedBinding(t *testing.T) {
	for _, tamper := range []bool{false, true} {
		t.Run(fmt.Sprint(tamper), func(t *testing.T) {
			terminal := ValidateCompanyScope(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
			bridge := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tamper {
					scope := tenant.FromContext(r.Context())
					scope.CompanyID = "other-company"
					r = r.WithContext(tenant.WithScope(r.Context(), scope))
				}
				terminal.ServeHTTP(w, r)
			})
			handler := APIKeyMiddleware(stubAPIKeyVerifier{companyID: "company-1", tenantID: "tenant-1", keyID: "key-1"})(bridge)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product/", nil)
			req.Header.Set("X-API-Key", "lb_test")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			want := http.StatusOK
			if tamper {
				want = http.StatusForbidden
			}
			if res.Code != want {
				t.Fatalf("status=%d want=%d body=%s", res.Code, want, res.Body.String())
			}
		})
	}
}
