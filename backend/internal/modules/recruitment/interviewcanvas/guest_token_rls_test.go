package interviewcanvas

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// guestSessionRow is a pgx.Row fake matching scanSession's column shape,
// reporting a valid, enabled session for a fixed tenant/company.
type guestSessionRow struct {
	tenantID, companyID string
	// expiresAt is the guest link expiry; zero means an hour from now.
	expiresAt time.Time
	disabled  bool
}

func (r guestSessionRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = "session-1"
	*(dest[1].(*string)) = r.tenantID
	*(dest[2].(*string)) = r.companyID
	*(dest[3].(*string)) = "Interview"
	*(dest[4].(*string)) = ""
	*(dest[5].(*string)) = StatusActive
	*(dest[6].(*string)) = "guest-token-abc"
	*(dest[7].(*bool)) = !r.disabled
	*(dest[8].(*bool)) = false
	*(dest[9].(*json.RawMessage)) = json.RawMessage(`{}`)
	*(dest[10].(*json.RawMessage)) = json.RawMessage(`{}`)
	*(dest[11].(*string)) = ""
	*(dest[12].(*json.RawMessage)) = json.RawMessage(`{}`)
	*(dest[13].(*string)) = ""
	*(dest[14].(*string)) = ""
	*(dest[15].(*time.Time)) = time.Now()
	*(dest[16].(*time.Time)) = time.Now()
	*(dest[17].(**time.Time)) = nil
	*(dest[18].(*time.Time)) = r.expiresAt
	if r.expiresAt.IsZero() {
		*(dest[18].(*time.Time)) = time.Now().Add(time.Hour)
	}
	return nil
}

// guestTokenScopePool is a minimal db.Pool fake that records the tenant.Scope
// in effect for the GetByGuestToken lookup and answers with a fixed row.
type guestTokenScopePool struct {
	db.Pool
	row         guestSessionRow
	queryScopes []tenant.Scope
}

func (p *guestTokenScopePool) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	p.queryScopes = append(p.queryScopes, tenant.FromContext(ctx))
	return p.row
}

// Repair 168: GetByGuestToken is a public, unauthenticated lookup. The
// caller's ctx carries no tenant scope (the tenant is not known until this
// query returns it), so the lookup must run under an RLS bypass rather than
// silently matching zero rows.
func TestGetByGuestToken_BypassesRLS(t *testing.T) {
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	repo := NewRepository(pool)

	row, err := repo.GetByGuestToken(context.Background(), "guest-token-abc")
	if err != nil {
		t.Fatalf("GetByGuestToken: %v", err)
	}
	if row.TenantID != "tenant-1" {
		t.Fatalf("unexpected row: %+v", row)
	}
	if len(pool.queryScopes) != 1 {
		t.Fatalf("expected exactly one QueryRow call, got %d", len(pool.queryScopes))
	}
	if !pool.queryScopes[0].IsSuperAdmin() {
		t.Fatalf("expected RLS bypass scope for guest-token discovery, got %+v", pool.queryScopes[0])
	}
}

// Repair 168: once the tenant is discovered, GetPublicSession must continue
// the plugin-enablement check in that session's tenant, not the unscoped ctx
// the public request arrived with -- IsModuleEnabled itself reads
// RLS-protected tables keyed off tenant.FromContext(ctx).
func TestGetPublicSession_ScopesPluginEnablementCheckToSessionTenant(t *testing.T) {
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	repo := NewRepository(pool)

	var capturedScope tenant.Scope
	var capturedTenantArg string
	h := NewHandler(repo, nil, nil, nil, func(ctx context.Context, tenantID, pluginID string) bool {
		capturedScope = tenant.FromContext(ctx)
		capturedTenantArg = tenantID
		return true
	}, nil)

	router := chi.NewRouter()
	router.Get("/public/interview-canvas/{token}", h.GetPublicSession)

	req := httptest.NewRequest(http.MethodGet, "/public/interview-canvas/guest-token-abc", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if capturedTenantArg != "tenant-1" {
		t.Fatalf("plugin-enablement check called with wrong tenant id: %q", capturedTenantArg)
	}
	if capturedScope.IsSuperAdmin() {
		t.Fatal("plugin-enablement check ran under a bypass scope instead of the session's tenant")
	}
	if capturedScope.TenantID != "tenant-1" || capturedScope.CompanyID != "company-1" {
		t.Fatalf("plugin-enablement check did not continue in the session's tenant: %+v", capturedScope)
	}
}

// Repair 168: same requirement for the guest WebSocket upgrade path.
func TestServeWS_ScopesPluginEnablementCheckToSessionTenant(t *testing.T) {
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	repo := NewRepository(pool)

	var capturedScope tenant.Scope
	checked := false
	h := NewHandler(repo, nil, nil, nil, func(ctx context.Context, tenantID, pluginID string) bool {
		checked = true
		capturedScope = tenant.FromContext(ctx)
		// Return false so the handler exits before attempting a real WS
		// upgrade (which httptest.NewRecorder cannot hijack).
		return false
	}, nil)

	router := chi.NewRouter()
	router.Get("/public/interview-canvas/{token}/ws", h.ServeWS)

	req := httptest.NewRequest(http.MethodGet, "/public/interview-canvas/guest-token-abc/ws", nil)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)

	if !checked {
		t.Fatal("plugin-enablement check was never invoked")
	}
	if capturedScope.IsSuperAdmin() {
		t.Fatal("plugin-enablement check ran under a bypass scope instead of the session's tenant")
	}
	if capturedScope.TenantID != "tenant-1" || capturedScope.CompanyID != "company-1" {
		t.Fatalf("plugin-enablement check did not continue in the session's tenant: %+v", capturedScope)
	}
}

// A guest link works only while enabled and unexpired; both failures look
// like a missing session, for the page and for the WebSocket upgrade.
func TestGuestLinkClosedWhenDisabledOrExpired(t *testing.T) {
	cases := map[string]guestSessionRow{
		"expired":  {tenantID: "tenant-1", companyID: "company-1", expiresAt: time.Now().Add(-time.Minute)},
		"disabled": {tenantID: "tenant-1", companyID: "company-1", disabled: true},
	}
	for name, row := range cases {
		t.Run(name, func(t *testing.T) {
			h := NewHandler(NewRepository(&guestTokenScopePool{row: row}), nil, nil, nil, recruitmentEnabled, nil)
			router := chi.NewRouter()
			h.MountPublic(router)
			for _, path := range []string{"/interview-canvas/guest-token-abc", "/interview-canvas/guest-token-abc/ws"} {
				resp := httptest.NewRecorder()
				router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
				if resp.Code != http.StatusNotFound {
					t.Fatalf("%s: expected 404, got %d: %s", path, resp.Code, resp.Body.String())
				}
			}
		})
	}
}

// The raw guest token is the credential: the public page resolves it directly
// (no JWT wrapping that could outlive a rotation or lose the token).
func TestPublicSessionResolvesRawGuestToken(t *testing.T) {
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	h := NewHandler(NewRepository(pool), nil, nil, nil, recruitmentEnabled, nil)
	router := chi.NewRouter()
	h.MountPublic(router)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/interview-canvas/guest-token-abc", nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(resp.Body.Bytes(), &body)
	data, _ := body["data"].(map[string]any)
	if data == nil {
		data = body
	}
	for _, private := range []string{"guest_token", "notes", "rubric", "questions", "recommendation"} {
		if _, ok := data[private]; ok {
			t.Fatalf("public session leaked %s: %v", private, data)
		}
	}
}
