//go:build integration

package systemhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestTenantSecurityRoutes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, otherTenant := uuid.NewString(), uuid.NewString()
	for _, id := range []string{tenantID, otherTenant} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'allowlist test')`, id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM tenant_erp_security WHERE tenant_id = ANY($1)`, []string{tenantID, otherTenant})
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = ANY($1)`, []string{tenantID, otherTenant})
	})

	store := erpsecurity.NewStore(testutil.OpenIntegrationRLSDBPool(t, ctx))
	r := chi.NewRouter()
	NewTenantSecurityRoutes(store, authztest.RealAuthorizationPort()).Mount(r)

	call := func(method, path, role, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.9:4000"
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: tenantID, CompanyID: "c1", UserID: "u1", Role: role}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	path := "/tenants/" + tenantID + "/security/ip-allowlist"
	var closed []string
	platformauth.SetWSDisconnectTenant(func(id string) { closed = append(closed, id) })
	t.Cleanup(func() { platformauth.SetWSDisconnectTenant(nil) })

	if rec := call(http.MethodGet, "/tenants/"+otherTenant+"/security/ip-allowlist", "tenant_admin", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("reading another tenant: %d", rec.Code)
	}
	if rec := call(http.MethodPut, path, "tenant_admin", `{"allowed_cidrs":["198.51.100.0/24"],"enforce_on_web":true}`); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("self-lockout save: %d %s", rec.Code, rec.Body.String())
	}
	if len(closed) != 0 {
		t.Fatalf("a refused save closed the live connections of %v", closed)
	}
	if rec := call(http.MethodPut, path, "tenant_admin", `{"allowed_cidrs":["203.0.113.0/24"],"enforce_on_web":true}`); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	// A live connection is asked for its address only when it opens, so the
	// ones that were open before the list was saved close.
	if !slices.Equal(closed, []string{tenantID}) {
		t.Fatalf("saving the list closed the live connections of %v", closed)
	}
	rec := call(http.MethodGet, path, "tenant_admin", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "203.0.113.0/24") {
		t.Fatalf("read back: %d %s", rec.Code, rec.Body.String())
	}

	// The log says who opened it and from what to what. A save that changes
	// nothing leaves no entry, and neither did the refused one above.
	if rec := call(http.MethodPut, path, "tenant_admin", `{"allowed_cidrs":["203.0.113.0/24"],"enforce_on_web":true}`); rec.Code != http.StatusOK {
		t.Fatalf("save again: %d %s", rec.Code, rec.Body.String())
	}
	entries := func(tenantID string) (n int, changes, actor string) {
		if err := admin.QueryRow(ctx, `SELECT count(*), COALESCE(max(changes::text), ''), COALESCE(max(actor_id), '')
			FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'IPAllowlist'`, tenantID).Scan(&n, &changes, &actor); err != nil {
			t.Fatal(err)
		}
		return n, changes, actor
	}
	if n, changes, actor := entries(tenantID); n != 1 || !strings.Contains(changes, "203.0.113.0/24") || !strings.Contains(changes, "enforce_on_web") || actor != "u1" {
		t.Fatalf("%d entries, by %q: %s", n, actor, changes)
	}

	// An operator's change is on the record of the workspace it opened.
	req := httptest.NewRequest(http.MethodPut, "/tenants/"+otherTenant+"/security/ip-allowlist", strings.NewReader(`{"allowed_cidrs":[],"enforce_on_api":true}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{UserID: "operator-1", Role: "platform_admin"}))
	operator := httptest.NewRecorder()
	r.ServeHTTP(operator, req)
	if operator.Code != http.StatusOK {
		t.Fatalf("operator save: %d %s", operator.Code, operator.Body.String())
	}
	if n, _, actor := entries(otherTenant); n != 1 || actor != "operator-1" {
		t.Fatalf("the other workspace has %d entries, by %q", n, actor)
	}
}
