package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestWsOriginChecker_EmptyOriginRejected(t *testing.T) {
	check := wsOriginChecker(nil)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "")
	if check(req) {
		t.Error("empty origin should be rejected")
	}
}

func TestWsOriginChecker_ExactMatch(t *testing.T) {
	check := wsOriginChecker([]string{"https://web.example.com"})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "https://web.example.com")
	if !check(req) {
		t.Error("exact origin should be allowed")
	}
}

func TestWsOriginChecker_LocalhostBlockedInProd(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	check := wsOriginChecker(nil)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	if check(req) {
		t.Error("localhost should be rejected in production ")
	}
}

func TestWsOriginChecker_LocalhostAllowedInDev(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	check := wsOriginChecker(nil)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	if !check(req) {
		t.Error("localhost should be allowed in development")
	}
}

func TestExtractWSToken_PrefersSubprotocolJWT(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxIn0.signature"
	req := httptest.NewRequest(http.MethodGet, "/ws?token=query-token", nil)
	req.Header.Set("Authorization", "Bearer header-token")
	req.Header.Set("Sec-WebSocket-Protocol", WsAppSubprotocol+", "+jwt)
	if got := extractWSToken(req, nil); got != jwt {
		t.Fatalf("expected subprotocol JWT, got %q", got)
	}
}

func TestExtractWSToken_HeaderWhenNoSubprotocol(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Authorization", "Bearer header-token")
	if got := extractWSToken(req, nil); got != "header-token" {
		t.Fatalf("expected header token, got %q", got)
	}
}

func TestExtractWSToken_EmptyWithoutAuth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	if got := extractWSToken(req, nil); got != "" {
		t.Fatalf("expected empty token, got %q", got)
	}
}

func TestHandleWebSocket_InvalidTokenRejected(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	handler := HandleWebSocket(&WSHub{}, jwtMgr, nil, []string{"http://localhost:5173"})

	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	req.Header.Set("Origin", "http://localhost:5173")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d (body=%s)", rr.Code, rr.Body.String())
	}
}

// stubWSScope answers the handshake's tenant and company questions from maps.
type stubWSScope struct {
	tenants map[string]bool
	members map[string]bool // "user/tenant"
}

func (s stubWSScope) TenantExists(_ context.Context, tenantID string) error {
	if s.tenants[tenantID] {
		return nil
	}
	return pgx.ErrNoRows
}

func (s stubWSScope) UserCanAccessTenant(_ context.Context, userID, tenantID string) (bool, error) {
	return s.members[userID+"/"+tenantID], nil
}

func (stubWSScope) UserCanAccessCompany(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func TestResolveWSTenantID_TokenTenantIsAuthoritative(t *testing.T) {
	claims := &platformauth.Claims{UserID: "u1", TenantID: "claim-tenant", Role: "admin"}
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)

	// No host tenant (apex/API host), or the token's own tenant host.
	for _, host := range []string{"", "claim-tenant"} {
		ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: host})
		got, err := resolveWSTenantID(ctx, claims, req, nil)
		if err != nil || got != "claim-tenant" {
			t.Fatalf("host %q: tenant = %q, err = %v; want claim-tenant", host, got, err)
		}
	}
}

// A token of one tenant presented on another tenant's host used to join the
// host tenant's hub (presence and tenant-wide broadcasts of a foreign tenant).
func TestResolveWSTenantID_RejectsAnotherTenantsHost(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "victim-tenant"})
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	scope := stubWSScope{tenants: map[string]bool{"victim-tenant": true}}

	claims := &platformauth.Claims{UserID: "u1", TenantID: "own-tenant", Role: "tenant_admin"}
	got, err := resolveWSTenantID(ctx, claims, req, scope)
	if got != "" || !apperr.IsForbidden(err) {
		t.Fatalf("tenant user on a foreign host: tenant = %q, err = %v; want a 403", got, err)
	}

	// A self-signup setup_admin has no tenant in its token and no membership.
	claims = &platformauth.Claims{UserID: "signup-1", Role: "setup_admin"}
	if got, err := resolveWSTenantID(ctx, claims, req, scope); got != "" || err != nil {
		t.Fatalf("setup_admin without membership joined %q (err %v)", got, err)
	}

	// A tenant-less token of an ordinary role names no tenant at all.
	claims = &platformauth.Claims{UserID: "u2", Role: "customer"}
	if got, err := resolveWSTenantID(ctx, claims, req, scope); got != "" || err != nil {
		t.Fatalf("tenant-less customer token joined %q (err %v)", got, err)
	}
}

func TestResolveWSTenantID_TenantlessOperatorsJoinAfterAccessCheck(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t-host"})
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	scope := stubWSScope{
		tenants: map[string]bool{"t-host": true},
		members: map[string]bool{"owner-1/t-host": true},
	}

	admin := &platformauth.Claims{UserID: "admin-1", Role: "platform_admin"}
	if got, err := resolveWSTenantID(ctx, admin, req, scope); err != nil || got != "t-host" {
		t.Fatalf("platform admin on a tenant host: tenant = %q, err = %v", got, err)
	}
	owner := &platformauth.Claims{UserID: "owner-1", Role: "setup_admin"}
	if got, err := resolveWSTenantID(ctx, owner, req, scope); err != nil || got != "t-host" {
		t.Fatalf("setup_admin bootstrapping its tenant: tenant = %q, err = %v", got, err)
	}
}

func TestResolveWSTenantID_PlatformAdminUsesTenantQuery(t *testing.T) {
	claims := &platformauth.Claims{UserID: "admin-1", Role: "platform_admin"}
	req := httptest.NewRequest(http.MethodGet, "/ws?tenant_id=cd0c2287-4901-4148-848e-870247999415", nil)
	if got, _ := resolveWSTenantID(t.Context(), claims, req, nil); got != "" {
		t.Fatalf("without queries should not resolve tenant, got %q", got)
	}
	scope := stubWSScope{tenants: map[string]bool{"cd0c2287-4901-4148-848e-870247999415": true}}
	if got, _ := resolveWSTenantID(t.Context(), claims, req, scope); got != "cd0c2287-4901-4148-848e-870247999415" {
		t.Fatalf("platform admin tenant_id query = %q", got)
	}
}

func TestResolveWSTenantID_RejectsTenantInjectionForRegularUsers(t *testing.T) {
	claims := &platformauth.Claims{UserID: "u1", Role: "admin"}
	req := httptest.NewRequest(http.MethodGet, "/ws?tenant_id=other-tenant", nil)
	if got, _ := resolveWSTenantID(t.Context(), claims, req, nil); got != "" {
		t.Fatalf("regular user must not inject tenant via query, got %q", got)
	}
}

func TestHandleWebSocket_RejectsAuthenticatedRequestWithoutTenant(t *testing.T) {
	handler := HandleWebSocket(&WSHub{}, nil, nil, []string{"http://localhost:5173"})
	ctx := platformhttp.WithClaimsForTest(t.Context(), &platformauth.Claims{
		UserID: "platform-admin",
		Role:   "platform_admin",
	})
	req := httptest.NewRequest(http.MethodGet, "/ws", nil).WithContext(ctx)
	req.Header.Set("Origin", "http://localhost:5173")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing tenant scope, got %d (body=%s)", rr.Code, rr.Body.String())
	}
}

func TestParseSecWebSocketProtocols(t *testing.T) {
	if got := parseSecWebSocketProtocols(""); got != nil {
		t.Fatalf("empty header: got %#v", got)
	}
	got := parseSecWebSocketProtocols(WsAppSubprotocol + ", eyJhbGciOiJIUzI1NiJ.aaaaaaaa.bbbbbbbb")
	if len(got) != 2 || got[0] != WsAppSubprotocol || got[1] != "eyJhbGciOiJIUzI1NiJ.aaaaaaaa.bbbbbbbb" {
		t.Fatalf("unexpected parse: %#v", got)
	}
}

func TestNegotiateWSSubprotocol(t *testing.T) {
	if g := negotiateWSSubprotocol(""); g != "" {
		t.Fatalf("empty: want empty, got %q", g)
	}
	if g := negotiateWSSubprotocol("other, " + WsAppSubprotocol); g != WsAppSubprotocol {
		t.Fatalf("want app subprotocol, got %q", g)
	}
}

func TestLooksLikeJWT(t *testing.T) {
	if platformhttp.LooksLikeJWT(WsAppSubprotocol) {
		t.Error("dotted app id should not look like JWT")
	}
	jwt := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	if !platformhttp.LooksLikeJWT(jwt) {
		t.Error("valid-shaped JWT should match")
	}
}

func TestHandleWebSocket_RejectsCompanyQueryWhenQueriesMissing(t *testing.T) {
	handler := HandleWebSocket(&WSHub{}, nil, nil, []string{"http://localhost:5173"})
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		UserID:   "u1",
		TenantID: "t1",
	})
	ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{
		UserID:   "u1",
		TenantID: "t1",
	})
	req := httptest.NewRequest(http.MethodGet, "/ws?company_id=c-deny", nil).WithContext(ctx)
	req.Header.Set("Origin", "http://localhost:5173")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing company access validator, got %d (body=%s)", rr.Code, rr.Body.String())
	}
}

func TestWsOriginChecker_SameOriginAndLoopback(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	check := wsOriginChecker(nil)

	req, _ := http.NewRequest(http.MethodGet, "/ws", nil)
	req.Host = "api.example.com"
	req.Header.Set("Origin", "http://api.example.com")
	if !check(req) {
		t.Error("same origin should be allowed")
	}

	req, _ = http.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	if !check(req) {
		t.Error("localhost origin should be allowed")
	}

	req, _ = http.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "http://127.0.0.1:5173")
	if !check(req) {
		t.Error("127.0.0.1 origin should be allowed")
	}

	req, _ = http.NewRequest(http.MethodGet, "/ws", nil)
	req.Header.Set("Origin", "http://mytenant.localhost:5173")
	if !check(req) {
		t.Error("tenant.localhost origin should be allowed")
	}
}

func TestWsOriginChecker_RejectsSchemeMismatchOnSameHost(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	check := wsOriginChecker(nil)

	req := httptest.NewRequest(http.MethodGet, "https://api.example.com/ws", nil)
	req.Host = "api.example.com"
	req.Header.Set("Origin", "http://api.example.com")
	if check(req) {
		t.Fatal("http origin must not match https WebSocket request on same host")
	}

	req.Header.Set("Origin", "https://api.example.com")
	if !check(req) {
		t.Fatal("https origin should match https WebSocket request on same host")
	}
}

func TestWsMessageMatchesClient_RejectsCrossTenant(t *testing.T) {
	client := &WSClient{tenantID: "t1", companyID: "c1"}
	msg := WSMessage{
		Type: "subscribe",
		Data: map[string]any{"tenant_id": "t-other"},
	}
	if wsMessageMatchesClient(msg, client) {
		t.Fatal("expected cross-tenant message to be rejected")
	}
}

func TestWsMessageMatchesClient_AllowsMatchingScope(t *testing.T) {
	client := &WSClient{tenantID: "t1", companyID: "c1"}
	msg := WSMessage{
		Type: "subscribe",
		Data: map[string]any{"tenant_id": "t1", "topic": "tenant:t1:orders"},
	}
	if !wsMessageMatchesClient(msg, client) {
		t.Fatal("expected matching tenant message to be allowed")
	}
}

func TestWsMessageMatchesClient_RejectsTopicTenantMismatch(t *testing.T) {
	client := &WSClient{tenantID: "t1"}
	msg := WSMessage{
		Type: "subscribe",
		Data: map[string]any{"topic": "tenant:t-other"},
	}
	if wsMessageMatchesClient(msg, client) {
		t.Fatal("expected topic tenant mismatch to be rejected")
	}
}
