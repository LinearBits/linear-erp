package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestTenantScopeMiddleware_PlatformAdminUsesXTenantIDWhenJWTHasNoTenant(t *testing.T) {
	claims := &platformauth.Claims{
		UserID:   "admin-1",
		Role:     "platform_admin",
		TenantID: "",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	}
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.TenantID != "ten-from-header" {
			t.Fatalf("expected tenant from X-Tenant-ID, got %q", scope.TenantID)
		}
		if scope.ImpersonatorID != claims.UserID {
			t.Fatalf("expected impersonator id %q, got %q", claims.UserID, scope.ImpersonatorID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Company", nil)
	req.Header.Set("X-Tenant-ID", "ten-from-header")
	ctx := WithClaimsForTest(req.Context(), claims)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_IgnoresXTenantIDForNonElevatedRole(t *testing.T) {
	claims := &platformauth.Claims{
		UserID:   "u1",
		Role:     "tenant_admin",
		TenantID: "",
	}
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.TenantID != "" {
			t.Fatalf("non-elevated role must not take tenant from X-Tenant-ID, got %q", scope.TenantID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	req.Header.Set("X-Tenant-ID", "evil-tenant")
	ctx := WithClaimsForTest(req.Context(), claims)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_KeepsJWTCompanyWhenHeaderConflicts(t *testing.T) {
	claims := &platformauth.Claims{
		UserID:    "u1",
		Role:      "manager",
		TenantID:  "tenant-1",
		CompanyID: "company-token",
	}
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.CompanyID != "company-token" {
			t.Fatalf("expected company from JWT claim, got %q", scope.CompanyID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product/list", nil)
	req.Header.Set("X-Company-ID", "company-header")
	ctx := WithClaimsForTest(req.Context(), claims)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_UsesSignedCustomerIdentity(t *testing.T) {
	claims := &platformauth.Claims{UserID: "u1", Role: "customer", TenantID: "tenant-1", CompanyID: "company-1", CustomerID: "customer-1"}
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := tenant.FromContext(r.Context()).CustomerID; got != "customer-1" {
			t.Fatalf("customer identity = %q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Sale", nil)
	req.Header.Set("X-Customer-ID", "other")
	req = req.WithContext(WithClaimsForTest(req.Context(), claims))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_UsesHeaderCompanyWhenJWTCompanyMissing(t *testing.T) {
	claims := &platformauth.Claims{
		UserID:   "u1",
		Role:     "manager",
		TenantID: "tenant-1",
	}
	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.CompanyID != "company-header" {
			t.Fatalf("expected company from header fallback, got %q", scope.CompanyID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product/list", nil)
	req.Header.Set("X-Company-ID", "company-header")
	ctx := WithClaimsForTest(req.Context(), claims)
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
