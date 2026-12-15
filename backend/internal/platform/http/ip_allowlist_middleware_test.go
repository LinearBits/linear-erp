package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

type staticAllowlist struct {
	settings *erpsecurity.Settings
	err      error
}

func (s staticAllowlist) Get(context.Context, string) (*erpsecurity.Settings, error) {
	return s.settings, s.err
}

func TestTenantIPAllowlistMiddleware(t *testing.T) {
	webOnly := &erpsecurity.Settings{AllowedCIDRs: []string{"203.0.113.0/24"}, EnforceOnWeb: true}
	cases := []struct {
		name   string
		source staticAllowlist
		scope  tenant.Scope
		remote string
		want   int
	}{
		{"allowed address", staticAllowlist{settings: webOnly}, tenant.Scope{TenantID: "t1", Role: "manager"}, "203.0.113.7:1", http.StatusOK},
		{"blocked address", staticAllowlist{settings: webOnly}, tenant.Scope{TenantID: "t1", Role: "manager"}, "198.51.100.7:1", http.StatusForbidden},
		{"no tenant", staticAllowlist{settings: webOnly}, tenant.Scope{}, "198.51.100.7:1", http.StatusOK},
		{"platform operator", staticAllowlist{settings: webOnly}, tenant.Scope{TenantID: "t1", Role: "platform_admin"}, "198.51.100.7:1", http.StatusOK},
		{"enforcement off", staticAllowlist{settings: &erpsecurity.Settings{AllowedCIDRs: []string{"203.0.113.0/24"}}}, tenant.Scope{TenantID: "t1", Role: "manager"}, "198.51.100.7:1", http.StatusOK},
		{"lookup failure fails closed", staticAllowlist{err: errors.New("db down")}, tenant.Scope{TenantID: "t1", Role: "manager"}, "203.0.113.7:1", http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := TenantIPAllowlistMiddleware(tc.source)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
			req.RemoteAddr = tc.remote
			req = req.WithContext(tenant.WithScope(req.Context(), tc.scope))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
