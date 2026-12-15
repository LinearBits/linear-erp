package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubHostSystemService struct {
	tenantsByHost map[string]map[string]any
}

func (s *stubHostSystemService) GetTenantByHosts(_ context.Context, hosts []string) (map[string]any, error) {
	for _, host := range hosts {
		if tenantData, ok := s.tenantsByHost[host]; ok {
			return tenantData, nil
		}
	}
	return nil, nil
}

func TestHostTenantMiddleware_PrefersFullHostBeforeFallback(t *testing.T) {
	systemSvc := &stubHostSystemService{
		tenantsByHost: map[string]map[string]any{
			"acme.custom.com": {"id": "tenant-full"},
			"acme":            {"id": "tenant-fallback"},
		},
	}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "tenant-full" {
				t.Fatalf("expected tenant-full from full host, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeCustomer {
				t.Fatalf("expected signup mode customer, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "acme.custom.com"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHostTenantMiddleware_UsesSubdomainFallback(t *testing.T) {
	systemSvc := &stubHostSystemService{
		tenantsByHost: map[string]map[string]any{
			"acme": {"id": "tenant-fallback"},
		},
	}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "tenant-fallback" {
				t.Fatalf("expected tenant-fallback from subdomain fallback, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeCustomer {
				t.Fatalf("expected signup mode customer, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "acme.linearbits.com"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHostTenantMiddleware_MarksAppDevSubdomainAsTenantBootstrap(t *testing.T) {
	systemSvc := &stubHostSystemService{tenantsByHost: map[string]map[string]any{}}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "" {
				t.Fatalf("expected empty tenant id, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeTenantBootstrap {
				t.Fatalf("expected tenant bootstrap signup mode, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "app-dev.linearbits.com"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHostTenantMiddleware_MarksNonTenantHostAsTenantBootstrap(t *testing.T) {
	systemSvc := &stubHostSystemService{tenantsByHost: map[string]map[string]any{}}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "" {
				t.Fatalf("expected empty tenant id, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeTenantBootstrap {
				t.Fatalf("expected tenant bootstrap signup mode, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "erp-proxy-example.up.railway.app"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_PreservesHostTenantWhenClaimTenantMissing(t *testing.T) {
	SetSetupAdminTenantClaimCheck(func(context.Context, string, string) (bool, error) { return true, nil })
	t.Cleanup(func() { SetSetupAdminTenantClaimCheck(nil) })
	baseCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-host"})
	baseCtx = WithClaimsForTest(baseCtx, &platformauth.Claims{
		UserID: "u-1",
		Role:   "setup_admin",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	})

	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.TenantID != "tenant-host" {
			t.Fatalf("expected host tenant to be preserved, got %q", scope.TenantID)
		}
		if scope.UserID != "u-1" {
			t.Fatalf("expected user id from claims, got %q", scope.UserID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(baseCtx)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_RejectsHostClaimMismatchForRegularRoles(t *testing.T) {
	baseCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-host"})
	baseCtx = WithClaimsForTest(baseCtx, &platformauth.Claims{
		UserID:   "u-2",
		TenantID: "tenant-claims",
		Role:     "tenant_admin",
	})

	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(baseCtx)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on mismatch, got %d", rr.Code)
	}
}

func TestHostTenantMiddleware_MarksBaseDomainAsTenantBootstrap(t *testing.T) {
	systemSvc := &stubHostSystemService{tenantsByHost: map[string]map[string]any{}}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "" {
				t.Fatalf("expected empty tenant id, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeTenantBootstrap {
				t.Fatalf("expected tenant bootstrap signup mode, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "linearbits.com"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHostTenantMiddleware_MarksReservedSubdomainAsTenantBootstrap(t *testing.T) {
	systemSvc := &stubHostSystemService{tenantsByHost: map[string]map[string]any{}}
	handler := HostTenantMiddleware(
		systemSvc,
		"linearbits.com",
	)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID != "" {
				t.Fatalf("expected empty tenant id, got %q", scope.TenantID)
			}
			if scope.SignupMode != tenant.SignupModeTenantBootstrap {
				t.Fatalf("expected tenant bootstrap signup mode, got %q", scope.SignupMode)
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "signup.linearbits.com"
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_Impersonation_SetsImpersonatorID(t *testing.T) {
	baseCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-target"})
	baseCtx = WithClaimsForTest(baseCtx, &platformauth.Claims{
		UserID: "admin-id",
		Role:   "platform_admin",
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	})

	handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.FromContext(r.Context())
		if scope.ImpersonatorID != "admin-id" {
			t.Fatalf("expected impersonator id admin-id, got %q", scope.ImpersonatorID)
		}
		if scope.ImpersonatorRole != "platform_admin" {
			t.Fatalf("expected impersonator role platform_admin, got %q", scope.ImpersonatorRole)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(baseCtx)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestTenantScopeMiddleware_SetupAdminCannotEnterTenantItDidNotCreate(t *testing.T) {
	for name, check := range map[string]SetupAdminTenantClaimCheck{
		"no check installed":                nil,
		"tenant not created by the account": func(context.Context, string, string) (bool, error) { return false, nil },
	} {
		t.Run(name, func(t *testing.T) {
			SetSetupAdminTenantClaimCheck(check)
			t.Cleanup(func() { SetSetupAdminTenantClaimCheck(nil) })
			baseCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "victim-tenant"})
			baseCtx = WithClaimsForTest(baseCtx, &platformauth.Claims{
				UserID: "signup-1",
				Role:   "setup_admin",
				RegisteredClaims: jwt.RegisteredClaims{
					IssuedAt: jwt.NewNumericDate(time.Now()),
				},
			})
			handler := TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Fatal("setup_admin reached a tenant it does not own")
			}))
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(baseCtx))
			if rr.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", rr.Code)
			}
		})
	}
}
