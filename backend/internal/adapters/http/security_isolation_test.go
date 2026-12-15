package http_test

// security_isolation_test.go — integration-level tests for the critical security
// controls added during the End-to-End Security Review:
//
//  1. Entity handler returns 403 when no TenantID is in the request context
//     (defends against misconfigured routes that bypass HostTenantMiddleware).
//  2. URL-scoped tenant path mismatch returns 403 for regular users
//     (JWT tenant A, URL param /t/tenant-B/… → 403).
//
// Refresh-token reuse and login lockout are covered by the authcore store
// contract tests and the auth session service tests.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// ---------------------------------------------------------------------------
// 1. EntityHandler — missing tenant context → 403
// ---------------------------------------------------------------------------

// TestEntityHandler_MissingTenantContextReturns403 verifies that the defensive
// tenant assertion inside entityPermission middleware blocks all CUD operations
// when TenantID is absent from the context.  This guards against routes that
// are accidentally wired without HostTenantMiddleware / TenantScopeMiddleware.
func TestEntityHandler_MissingTenantContextReturns403(t *testing.T) {
	repo := newMockRepoForSecurity()
	h := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})

	// Inject claims with a role that has permissions but NO TenantID in scope.
	noTenantHandler := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// TenantID intentionally left empty.
			scope := tenant.Scope{UserID: "u-1", Role: "admin"}
			ctx := tenant.WithScope(r.Context(), scope)
			ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{
				UserID:   "u-1",
				TenantID: "",
				Role:     "admin",
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	r := chi.NewRouter()
	r.With(noTenantHandler).Mount("/entities", h.Routes())

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   map[string]any
	}{
		{"create", http.MethodPost, "/entities/Product/", map[string]any{"name": "x"}},
		{"update", http.MethodPut, "/entities/Product/some-id", map[string]any{"name": "y"}},
		{"delete", http.MethodDelete, "/entities/Product/some-id", nil},
		{"list", http.MethodGet, "/entities/Product/", nil},
		{"get", http.MethodGet, "/entities/Product/some-id", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader *bytes.Reader
			if tc.body != nil {
				b, _ := json.Marshal(tc.body)
				bodyReader = bytes.NewReader(b)
			} else {
				bodyReader = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, tc.path, bodyReader)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d (body=%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 2. URL-scoped tenant mismatch → 403
// ---------------------------------------------------------------------------
