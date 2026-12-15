package erp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// A platform operator's claims are rebuilt on every request. Dated from the
// request, the hour an operator may act inside a tenant never ran out; dated
// from their LinearBits sign-in, it does, however many requests they make.
func TestOperatorImpersonationWindowRunsFromSignIn(t *testing.T) {
	const tenantID = "8d0b6a4e-1c3f-4b7a-9e2d-5f6a7b8c9d0e"
	cases := []struct {
		name       string
		signedInAt time.Time
		want       int
	}{
		{"signed in ten minutes ago", time.Now().Add(-10 * time.Minute), http.StatusOK},
		{"signed in two hours ago, still busy", time.Now().Add(-2 * time.Hour), http.StatusForbidden},
		{"sign-in time unknown", time.Time{}, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolve := func(*http.Request) (*claims.Claims, error) {
				cl := sessionClaims(claims.Claims{UserID: "operator-1", Email: "ops@example.test", Role: "platform_admin"}, time.Now())
				return operatorClaimsIssuedAtSignIn(cl, tc.signedInAt), nil
			}
			handler := platformhttp.AuthMiddlewareWithSession(nil, resolve)(
				platformhttp.TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				})),
			)
			// Several requests in a row: each rebuilds the claims.
			for range 3 {
				req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Customer", nil)
				req.Header.Set("X-Tenant-ID", tenantID)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				if rec.Code != tc.want {
					t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
				}
			}
		})
	}
}

// Without a tenant the operator is not impersonating anyone: the console
// keeps working after the window, as before.
func TestOperatorConsoleUnaffectedByImpersonationWindow(t *testing.T) {
	resolve := func(*http.Request) (*claims.Claims, error) {
		cl := sessionClaims(claims.Claims{UserID: "operator-1", Email: "ops@example.test", Role: "platform_admin"}, time.Now())
		return operatorClaimsIssuedAtSignIn(cl, time.Now().Add(-3*time.Hour)), nil
	}
	handler := platformhttp.AuthMiddlewareWithSession(nil, resolve)(
		platformhttp.TenantScopeMiddleware(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})),
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/functions/getPlatformTenants", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
