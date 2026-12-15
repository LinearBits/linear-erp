package systemhttp

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestAllowlistCIDRs(t *testing.T) {
	got, err := allowlistCIDRs([]string{" 203.0.113.0/24 ", "", "198.51.100.7", "2001:db8::1"})
	if err != nil {
		t.Fatalf("valid list refused: %v", err)
	}
	want := []string{"203.0.113.0/24", "198.51.100.7/32", "2001:db8::1/128"}
	if !slices.Equal(got, want) {
		t.Fatalf("allowlist = %v, want %v", got, want)
	}
	if _, err := allowlistCIDRs([]string{"203.0.113.0/24", "office-ip", "10.0.0.0/33"}); err == nil ||
		!strings.Contains(err.Error(), "office-ip") || !strings.Contains(err.Error(), "10.0.0.0/33") {
		t.Fatalf("invalid entries not refused by name: %v", err)
	}
}

// An entry the list cannot use is refused before anything is saved: dropping
// the only entry would leave an empty list, which restricts nobody.
func TestTenantSecurityPutRefusesUnreadableEntry(t *testing.T) {
	r := chi.NewRouter()
	NewTenantSecurityRoutes(nil, authztest.RealAuthorizationPort()).Mount(r)
	req := httptest.NewRequest(http.MethodPut, "/tenants/t1/security/ip-allowlist",
		strings.NewReader(`{"allowed_cidrs":["203.0.113.9 office"],"enforce_on_web":true,"enforce_on_api":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.9:4000"
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("save with an unreadable entry = %d %s, want a refusal", rec.Code, rec.Body.String())
	}
}
