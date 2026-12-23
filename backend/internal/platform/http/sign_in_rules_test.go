package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// googleOnly accepts a Google sign-in and refuses every other.
type googleOnly struct {
	staticAllowlist
	until time.Time
}

func (s googleOnly) CheckSignIn(_ context.Context, _ string, in erpsecurity.SignIn, _ time.Time) (time.Time, error) {
	if in.Method != "google" {
		return time.Time{}, apperr.ForbiddenWithCode(apperr.ErrCodeSignInMethodNotAllowed, "sign in with Google")
	}
	return s.until, nil
}

func TestSignInRulesApplyToPeople(t *testing.T) {
	cases := []struct {
		name   string
		claims platformauth.Claims
		scope  tenant.Scope
		want   int
	}{
		{"accepted", platformauth.Claims{UserID: "u1", Role: "manager", SignInMethod: "google"}, tenant.Scope{TenantID: "t1"}, http.StatusOK},
		{"another method", platformauth.Claims{UserID: "u1", Role: "manager", SignInMethod: "password"}, tenant.Scope{TenantID: "t1"}, http.StatusForbidden},
		{"a token that does not say", platformauth.Claims{UserID: "u1", Role: "manager"}, tenant.Scope{TenantID: "t1"}, http.StatusForbidden},
		{"no workspace yet", platformauth.Claims{UserID: "u1", Role: "manager"}, tenant.Scope{}, http.StatusOK},
		{"till", platformauth.Claims{UserID: "d1", Role: "cashier", DeviceID: "d1"}, tenant.Scope{TenantID: "t1"}, http.StatusOK},
		{"API key", platformauth.Claims{UserID: "apikey:1", Role: "manager"}, tenant.Scope{TenantID: "t1"}, http.StatusOK},
		{"platform operator", platformauth.Claims{UserID: "op", Role: "platform_admin"}, tenant.Scope{TenantID: "t1"}, http.StatusOK},
		{"operator acting as a member", platformauth.Claims{UserID: "op", Role: "manager"}, tenant.Scope{TenantID: "t1", ImpersonatorID: "op"}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := SignInRulesMiddleware(googleOnly{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
			req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
			req = req.WithContext(tenant.WithScope(WithClaimsForTest(req.Context(), &tc.claims), tc.scope))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// A live connection meets the rules a request meets, and ends when the sign-in
// behind it stops counting.
func TestAdmitSocket(t *testing.T) {
	until := time.Now().Add(time.Hour)
	home := staticAllowlist{settings: &erpsecurity.Settings{AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: true}}
	source := googleOnly{staticAllowlist: home, until: until}
	admit := func(remote string, claims platformauth.Claims) (time.Time, error) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ws", nil)
		req.RemoteAddr = remote
		return AdmitSocket(req.Context(), source, req, &claims, "t1")
	}
	google := platformauth.Claims{UserID: "u1", Role: "manager", SignInMethod: "google"}
	if ends, err := admit("203.0.113.7:1", google); err != nil || !ends.Equal(until) {
		t.Fatalf("an accepted sign-in: %v, %v", ends, err)
	}
	if _, err := admit("198.51.100.7:1", google); !apperr.IsForbidden(err) {
		t.Fatalf("another network: %v", err)
	}
	if _, err := admit("203.0.113.7:1", platformauth.Claims{UserID: "u1", Role: "manager", SignInMethod: "password"}); !apperr.IsForbidden(err) {
		t.Fatalf("another method: %v", err)
	}
	if ends, err := admit("198.51.100.7:1", platformauth.Claims{UserID: "op", Role: "platform_admin"}); err != nil || !ends.IsZero() {
		t.Fatalf("a platform operator: %v, %v", ends, err)
	}
}
