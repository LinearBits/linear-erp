package erp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	erpapp "github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestResolveRequestSessionClaims_Guards(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
	stubApp := &erpapp.Application{}

	cases := []struct {
		name     string
		identity *PadIdentity
		status   int
		msg      string
		wantNil  bool
		wantCode int
	}{
		{
			name:     "no session returns nil",
			identity: nil,
			wantNil:  true,
		},
		{
			name:     "anonymous returns nil",
			identity: &PadIdentity{IsAnonymous: true},
			wantNil:  true,
		},
		{
			name:     "unauthorized returns nil",
			identity: nil,
			status:   http.StatusUnauthorized,
			wantNil:  true,
		},
		{
			name:     "suspended returns 403",
			identity: &PadIdentity{Email: "user@example.com", EmailVerified: true, IsSuspended: true},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "impersonating returns 403",
			identity: &PadIdentity{Email: "user@example.com", EmailVerified: true, IsImpersonating: true},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "missing email returns 403",
			identity: &PadIdentity{EmailVerified: true},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "unverified non-owner returns 403",
			identity: &PadIdentity{Email: "user@example.com", EmailVerified: false},
			wantCode: http.StatusForbidden,
		},
		{
			name:     "forbidden status from resolver returns 403",
			identity: &PadIdentity{Email: "user@example.com", EmailVerified: true},
			status:   http.StatusForbidden,
			msg:      "session revoked",
			wantCode: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &Runtime{
				app:          stubApp,
				sessionCache: newSessionClaimsCache(),
				padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
					return tc.identity, tc.status, tc.msg
				},
			}
			cl, err := rt.resolveRequestSessionClaims(req)
			if tc.wantNil {
				if err != nil || cl != nil {
					t.Fatalf("got cl=%v err=%v, want nil/nil", cl, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error (HTTP %d), got claims %+v", tc.wantCode, cl)
			}
			if got := apperr.HTTPStatus(err); got != tc.wantCode {
				t.Fatalf("got status %d err=%v, want %d", got, err, tc.wantCode)
			}
		})
	}
}

func TestResolveRequestSessionClaims_RejectsInvalidTenantHeader(t *testing.T) {
	rt := &Runtime{
		app:          &erpapp.Application{},
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
			return &PadIdentity{Email: "user@example.com", EmailVerified: true}, http.StatusOK, ""
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	req.Header.Set("X-Tenant-ID", "not-a-uuid")
	_, err := rt.resolveRequestSessionClaims(req)
	if err == nil || apperr.HTTPStatus(err) != http.StatusBadRequest {
		t.Fatalf("got err=%v, want 400 Bad Request", err)
	}
}

func TestAuthMiddlewareWithSession_AllowsSameOriginCookieAndRejectsMissingSession(t *testing.T) {
	mw := platformhttp.AuthMiddlewareWithSession(nil, func(r *http.Request) (*claims.Claims, error) {
		if r.Header.Get("Cookie") == "pad=valid" {
			return &claims.Claims{UserID: "erp-u1", TenantID: "t-1", Role: "tenant_admin"}, nil
		}
		return nil, nil
	})
	originMW := platformhttp.OriginCheckMiddleware([]string{"https://app.example.com"})
	chain := originMW(mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := platformhttp.UserFromContext(r.Context())
		if claims == nil || claims.UserID != "erp-u1" {
			t.Fatalf("expected resolved claims on context, got %+v", claims)
		}
		w.WriteHeader(http.StatusNoContent)
	})))

	// Unauthenticated POST with allowed origin -> 401 from AuthMiddlewareWithSession.
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product", nil)
	unauthReq.Header.Set("Origin", "https://app.example.com")
	unauthRec := httptest.NewRecorder()
	chain.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST status = %d, want 401", unauthRec.Code)
	}

	// Authenticated cookie POST with foreign origin -> 403 CSRF guard.
	csrfReq := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product", nil)
	csrfReq.Header.Set("Origin", "https://evil.example")
	csrfReq.Header.Set("Cookie", "pad=valid")
	csrfRec := httptest.NewRecorder()
	chain.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("foreign-origin POST status = %d, want 403", csrfRec.Code)
	}

	// Authenticated cookie POST with same host origin -> 204 without Bearer token.
	sameOriginReq := httptest.NewRequest(http.MethodPost, "http://pad.local/api/v1/entities/Product", nil)
	sameOriginReq.Host = "pad.local"
	sameOriginReq.Header.Set("Origin", "http://pad.local")
	sameOriginReq.Header.Set("Cookie", "pad=valid")
	sameOriginRec := httptest.NewRecorder()
	chain.ServeHTTP(sameOriginRec, sameOriginReq)
	if sameOriginRec.Code != http.StatusNoContent {
		t.Fatalf("same-origin cookie POST status = %d, want 204 (body=%s)", sameOriginRec.Code, sameOriginRec.Body.String())
	}
}

func TestResolveRequestSessionClaims_UninitializedRuntimeSignsNobodyIn(t *testing.T) {
	rt := &Runtime{
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
			return &PadIdentity{Email: "ada@example.com", EmailVerified: true}, http.StatusOK, ""
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
	if cl, err := rt.resolveRequestSessionClaims(req); err != nil || cl != nil {
		t.Fatalf("got cl=%v err=%v, want nil/nil", cl, err)
	}
}

func TestPadIdentityAccessError(t *testing.T) {
	cases := []struct {
		name     string
		identity *PadIdentity
		want     int
	}{
		{"no identity", nil, http.StatusUnauthorized},
		{"guest", &PadIdentity{IsAnonymous: true, Email: "g@example.com"}, http.StatusUnauthorized},
		{"suspended", &PadIdentity{Email: "a@example.com", EmailVerified: true, IsSuspended: true}, http.StatusForbidden},
		{"impersonating", &PadIdentity{Email: "a@example.com", EmailVerified: true, IsImpersonating: true}, http.StatusForbidden},
		{"no email", &PadIdentity{Email: "  ", EmailVerified: true}, http.StatusForbidden},
		{"unverified member", &PadIdentity{Email: "a@example.com"}, http.StatusForbidden},
		{"verified member", &PadIdentity{Email: "a@example.com", EmailVerified: true}, 0},
		{"unverified platform owner", &PadIdentity{Email: "o@example.com", IsPlatformOwner: true}, 0},
		{"delegated erp-platform viewer", &PadIdentity{Email: "staff@linearbits.com", CanViewERPPlatform: true}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.identity.AccessError()
			switch {
			case tc.want == 0 && got != nil:
				t.Fatalf("AccessError() = %+v, want nil", got)
			case tc.want != 0 && (got == nil || got.Status != tc.want || got.Message == ""):
				t.Fatalf("AccessError() = %+v, want status %d with a message", got, tc.want)
			}
		})
	}
}

func TestRequestScopeAndPlatformPaths(t *testing.T) {
	const tenantID = "8d0b6a4e-1c3f-4b7a-9e2d-5f6a7b8c9d0e"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ws?tenant_id="+tenantID+"&company_id=c-1", nil)
	gotTenant, gotCompany, err := requestScope(req)
	if err != nil || gotTenant != tenantID || gotCompany != "c-1" {
		t.Fatalf("query scope = %q %q %v", gotTenant, gotCompany, err)
	}
	req.Header.Set("X-Company-ID", "c-2")
	if _, gotCompany, _ = requestScope(req); gotCompany != "c-2" {
		t.Fatalf("header company = %q, want c-2 (headers win over query)", gotCompany)
	}

	for path, want := range map[string]bool{
		"/api/platform/tenants":                     true,
		"/api/v1/platform/dlq":                      true,
		"/api/v1/observability/query-performance":   true,
		"/api/v1/entities/PlatformSetting":          true,
		"/api/v1/entities/PlatformWorkflowTemplate": true,
		"/api/v1/entities/SystemSetting":            true,
		"/api/v1/workflow/platform/feature-flags":   true,
		"/api/v1/functions/platformMetrics":         true,
		"/api/v1/functions/getPlatformTenants":      true,
		"/api/v1/functions/getPlatformAuditLogs":    true,
		"/api/v1/functions/getPlatformAccessRows":   true,
		"/api/v1/functions/getSystemHealth":         true,
		"/api/v1/functions/assignTenantAdmin":       true,
		"/api/v1/functions/assignSuperAdmin":        true,
		"/api/v1/functions/provisionNewTenant":      true,
		"/api/v1/entities/Product":                  false,
		"/api/v1/auth/me":                           false,
	} {
		if got := isPlatformPath(path); got != want {
			t.Errorf("isPlatformPath(%q) = %v, want %v", path, got, want)
		}
	}

	platReq := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product/filter", nil)
	platReq.Header.Set("X-Auth-Surface", "platform")
	if !isPlatformAuthSurface(platReq) {
		t.Fatal("expected X-Auth-Surface: platform to be recognized as platform surface")
	}
	tenantReq := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product/filter", nil)
	tenantReq.Header.Set("X-Auth-Surface", "tenant")
	if isPlatformAuthSurface(tenantReq) {
		t.Fatal("expected X-Auth-Surface: tenant not to be treated as platform surface")
	}
}

func TestSessionClaimsCache(t *testing.T) {
	cache := newSessionClaimsCache()
	now := time.Now().UTC()
	ada := sessionKey{kind: sessionWorkspace, email: "ada@example.com", tenantID: "t1"}
	adaUnscoped := sessionKey{kind: sessionUnscoped, email: "ada@example.com"}
	bo := sessionKey{kind: sessionWorkspace, email: "bo@example.com", tenantID: "t1"}
	put := func(key sessionKey, userID string) {
		_, generation := cache.get(key, now)
		cache.set(key, &claims.Claims{UserID: userID, TenantID: key.tenantID}, now, generation)
	}
	for _, k := range []sessionKey{ada, adaUnscoped, bo} {
		put(k, k.email)
	}

	if got, _ := cache.get(ada, now.Add(2*time.Second)); got == nil || got.UserID != "ada@example.com" {
		t.Fatalf("expected a hit, got claims=%+v", got)
	}
	if got, _ := cache.get(ada, now.Add(sessionClaimsCacheTTL)); got != nil {
		t.Fatal("expected an expired entry to miss")
	}

	cache.forget("ada@example.com")
	for _, k := range []sessionKey{ada, adaUnscoped} {
		if got, _ := cache.get(k, now); got != nil {
			t.Fatalf("forget kept %+v", k)
		}
	}
	if got, _ := cache.get(bo, now); got == nil {
		t.Fatal("forget dropped another member's session")
	}

	rt := &Runtime{sessionCache: cache}
	rt.InvalidateSessionForEmail("  BO@EXAMPLE.COM ")
	if got, _ := cache.get(bo, now); got != nil {
		t.Fatal("InvalidateSessionForEmail failed to clear normalized member session")
	}

	adaT2 := sessionKey{kind: sessionWorkspace, email: "ada@example.com", tenantID: "t2"}
	put(ada, "u-ada")
	put(adaT2, "u-ada")
	cache.forgetTenant("t1")
	if got, _ := cache.get(ada, now); got != nil {
		t.Fatal("forgetTenant failed to clear t1 session")
	}
	if got, _ := cache.get(adaT2, now); got == nil {
		t.Fatal("forgetTenant cleared unrelated t2 session")
	}
	cache.forgetAll()
	if got, _ := cache.get(adaT2, now); got != nil {
		t.Fatal("forgetAll failed to clear remaining session")
	}
}

func TestSessionClaimsCacheInvalidationDuringFill(t *testing.T) {
	now := time.Now()
	key := sessionKey{kind: sessionWorkspace, email: "employee@example.com", tenantID: "t1"}
	cache := newSessionClaimsCache()
	_, generation := cache.get(key, now)
	cache.forgetTenant(key.tenantID)
	cache.set(key, &claims.Claims{UserID: "employee"}, now, generation)
	if cached, _ := cache.get(key, now); cached != nil {
		t.Fatal("a fill started before invalidation repopulated the cache")
	}
}

func TestSessionClaimsCacheKeepsOtherEntriesAtCapacity(t *testing.T) {
	now := time.Now()
	cache := newSessionClaimsCache()
	for i := range sessionClaimsCacheMax + 1 {
		key := sessionKey{kind: sessionWorkspace, companyID: strconv.Itoa(i)}
		_, generation := cache.get(key, now)
		cache.set(key, &claims.Claims{UserID: "employee"}, now, generation)
	}
	for i := range sessionClaimsCacheMax + 1 {
		key := sessionKey{kind: sessionWorkspace, companyID: strconv.Itoa(i)}
		cached, _ := cache.get(key, now)
		if (cached == nil) != (i == 0) {
			t.Fatalf("unexpected cache state for company %d", i)
		}
	}
}

func TestDelegatedERPPlatformViewVsManageEnforcement(t *testing.T) {
	viewer := &PadIdentity{
		Email:              "staff@linearbits.com",
		CanViewERPPlatform: true,
		EmailVerified:      true,
	}
	if !viewer.HasPlatformAccess() || viewer.HasPlatformManageAccess() {
		t.Fatalf("unexpected platform capabilities for viewer: %+v", viewer)
	}

	rt := &Runtime{
		app:          &erpapp.Application{},
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
			return viewer, http.StatusOK, ""
		},
	}
	writeReq := httptest.NewRequest(http.MethodPost, "/api/v1/functions/provisionNewTenant", nil)
	_, err := rt.resolveRequestSessionClaims(writeReq)
	if err == nil || apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("expected 403 for view-only delegated admin write, got err=%v", err)
	}

	readFilter := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Tenant/filter", nil)
	if isPlatformWriteRequest(readFilter) {
		t.Fatal("expected entity filter POST not to be treated as write")
	}
	readFn := httptest.NewRequest(http.MethodPost, "/api/v1/functions/getPlatformTenants", nil)
	if isPlatformWriteRequest(readFn) {
		t.Fatal("expected get* RPC POST not to be treated as write")
	}
	if !isPlatformWriteRequest(writeReq) {
		t.Fatal("expected provisionNewTenant POST to be treated as write")
	}
}

func TestPlatformOperatorClaimsByIdentityAndRoute(t *testing.T) {
	const tenantID = "8d0b6a4e-1c3f-4b7a-9e2d-5f6a7b8c9d0e"
	owner := &PadIdentity{Email: "owner@linearbits.com", EmailVerified: true, IsPlatformOwner: true}
	viewer := &PadIdentity{Email: "staff@linearbits.com", EmailVerified: true, CanViewERPPlatform: true}
	manager := &PadIdentity{Email: "ops@linearbits.com", EmailVerified: true, CanViewERPPlatform: true, CanManageERPPlatform: true}
	member := &PadIdentity{Email: "ada@example.com", EmailVerified: true}

	cases := []struct {
		name     string
		identity *PadIdentity
		method   string
		path     string
		surface  bool
		tenant   string
		want     bool
	}{
		{"view delegate browsing a workspace's customers", viewer, http.MethodPost, "/api/v1/entities/Customer/filter", true, tenantID, false},
		{"manage delegate browsing a workspace's customers", manager, http.MethodPost, "/api/v1/entities/Customer/filter", true, tenantID, false},
		{"delegate exporting a workspace", manager, http.MethodPost, "/api/v1/export/", true, tenantID, false},
		{"owner browsing a workspace's customers", owner, http.MethodPost, "/api/v1/entities/Customer/filter", true, tenantID, true},
		{"delegate on an operator route", viewer, http.MethodGet, "/api/platform/tenants", false, "", true},
		{"delegate reading platform tenants", viewer, http.MethodPost, "/api/v1/functions/getPlatformTenants", true, "", true},
		{"manage delegate updating a user from the console", manager, http.MethodPost, "/api/v1/functions/updateUser", true, tenantID, true},
		{"manage delegate resetting MFA from the console", manager, http.MethodPost, "/api/v1/functions/resetUserMFA", true, tenantID, true},
		{"delegate toggling a module from the console", manager, http.MethodPost, "/api/v1/plugins/toggle/crm", true, tenantID, true},
		{"delegate reviewing a workspace's flags", viewer, http.MethodGet, "/api/v1/workflow/tenants/" + tenantID + "/feature-flags/revisions", true, tenantID, true},
		{"console function names match exactly", manager, http.MethodPost, "/api/v1/functions/updateUserPreferences", true, tenantID, false},
		{"console functions need the console header", manager, http.MethodPost, "/api/v1/functions/updateUser", false, tenantID, false},
		{"member claiming the console header", member, http.MethodPost, "/api/v1/entities/Customer/filter", true, tenantID, false},
		{"delegate asking who they are", viewer, http.MethodGet, "/api/v1/auth/me", false, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.surface {
				req.Header.Set("X-Auth-Surface", "platform")
			}
			if got := actsAsPlatformOperator(tc.identity, req, tc.tenant); got != tc.want {
				t.Fatalf("actsAsPlatformOperator = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPlatformOperatorRefusals(t *testing.T) {
	owner := &PadIdentity{Email: "owner@linearbits.com", EmailVerified: true, IsPlatformOwner: true}
	viewer := &PadIdentity{Email: "staff@linearbits.com", EmailVerified: true, CanViewERPPlatform: true}
	manager := &PadIdentity{Email: "ops@linearbits.com", EmailVerified: true, CanViewERPPlatform: true, CanManageERPPlatform: true}

	cases := []struct {
		name     string
		identity *PadIdentity
		path     string
		refused  bool
	}{
		{"manage delegate saving a plan", manager, "/api/v1/functions/platformSavePlan", true},
		{"manage delegate deleting a workspace", manager, "/api/v1/functions/platformDeleteTenant", true},
		{"manage delegate restoring a workspace", manager, "/api/v1/functions/platformRestoreTenant", true},
		{"manage delegate letting an erasure go on", manager, "/api/v1/functions/platformHoldWorkspaceErasure", true},
		{"owner restoring a workspace", owner, "/api/v1/functions/platformRestoreTenant", false},
		{"manage delegate assigning tenant admin", manager, "/api/v1/functions/assignTenantAdmin", true},
		{"manage delegate assigning super admin", manager, "/api/v1/functions/assignSuperAdmin", true},
		{"manage delegate accessing cross-tenant SystemSetting", manager, "/api/v1/entities/SystemSetting", true},
		{"view delegate reading cross-tenant SystemSetting", viewer, "/api/v1/entities/SystemSetting/filter", true},
		{"manage delegate spelling SystemSetting with an underscore", manager, "/api/v1/entities/SystemSetting_", true},
		{"manage delegate changing a SystemSetting_ record", manager, "/api/v1/entities/SystemSetting_/s-1", true},
		{"view delegate reading System_Setting", viewer, "/api/v1/entities/SystemSetting__/filter", true},
		{"owner assigning tenant admin", owner, "/api/v1/functions/assignTenantAdmin", false},
		{"owner reading SystemSetting", owner, "/api/v1/entities/SystemSetting", false},
		{"manage delegate deleting a workspace with trailing space", manager, "/api/v1/functions/platformDeleteTenant%20", true},
		{"manage delegate saving a plan with leading space", manager, "/api/v1/functions/%20platformSavePlan", true},
		{"owner-only names match case-insensitively", manager, "/api/v1/functions/PlatformSavePlan/", true},
		{"owner saving a plan", owner, "/api/v1/functions/platformSavePlan", false},
		{"owner deleting a workspace", owner, "/api/v1/functions/platformDeleteTenant", false},
		{"manage delegate suspending a workspace", manager, "/api/v1/functions/platformSetTenantActive", false},
		{"manage delegate starting a background job", manager, "/api/v1/functions/platformRunJob", false},
		{"view delegate starting a background job", viewer, "/api/v1/functions/platformRunJob", true},
		{"manage delegate updating a user", manager, "/api/v1/functions/updateUser", false},
		{"view delegate writing", viewer, "/api/v1/functions/provisionNewTenant", true},
		{"view delegate reading", viewer, "/api/v1/functions/getPlatformUsers", false},
		{"view delegate reading with trailing space treated as write", viewer, "/api/v1/functions/getPlatformUsers%20", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			err := platformOperatorRefusal(tc.identity, req)
			if tc.refused != (err != nil) {
				t.Fatalf("platformOperatorRefusal = %v, want refused=%v", err, tc.refused)
			}
			if err != nil && apperr.HTTPStatus(err) != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", apperr.HTTPStatus(err))
			}
		})
	}

	// Refused before any operator account is looked up.
	rt := &Runtime{
		app:          &erpapp.Application{},
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
			return manager, http.StatusOK, ""
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/platformSavePlan", nil)
	req.Header.Set("X-Auth-Surface", "platform")
	if _, err := rt.resolveRequestSessionClaims(req); err == nil || apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("manage delegate platformSavePlan err = %v, want 403", err)
	}
}

func TestSessionClaimsSetsFiniteExpiresAt(t *testing.T) {
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	cl := sessionClaims(claims.Claims{
		UserID:   "u1",
		TenantID: "t1",
		Role:     "admin",
	}, now)
	if cl.ExpiresAt == nil {
		t.Fatal("sessionClaims must set a finite ExpiresAt for Pad-session WebSockets")
	}
	want := now.Add(padSessionClaimsTTL)
	if !cl.ExpiresAt.Time.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", cl.ExpiresAt.Time, want)
	}
}

func TestSystemWorkspaceRoleMappingAndAccessGate(t *testing.T) {
	if got := systemWorkspaceRoleForIdentity(&PadIdentity{Email: "o@x.com", IsPlatformOwner: true}); got != "tenant_admin" {
		t.Fatalf("owner system role = %q, want tenant_admin", got)
	}
	if got := systemWorkspaceRoleForIdentity(&PadIdentity{Email: "m@x.com", CanManageERPPlatform: true}); got != "tenant_admin" {
		t.Fatalf("erp-platform:manage system role = %q, want tenant_admin", got)
	}
	if got := systemWorkspaceRoleForIdentity(&PadIdentity{Email: "v@x.com", CanViewERPPlatform: true}); got != "viewer" {
		t.Fatalf("erp-platform:view system role = %q, want viewer", got)
	}
	if got := systemWorkspaceRoleForIdentity(&PadIdentity{Email: "u@x.com", EmailVerified: true}); got != "" {
		t.Fatalf("customer system role = %q, want empty", got)
	}

	rt := &Runtime{
		app:          &erpapp.Application{},
		sessionCache: newSessionClaimsCache(),
		padSessionResolver: func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
			return &PadIdentity{Email: "customer@example.com", EmailVerified: true}, http.StatusOK, ""
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
	req.Header.Set("X-Tenant-ID", "00000000-0000-4000-8000-000000000001")
	if _, err := rt.resolveRequestSessionClaims(req); err == nil || apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("customer requesting system workspace err = %v, want 403", err)
	}

	gotDefault := defaultPlatformCompanyID([]CompanySummary{
		{ID: "c-plat", Code: "LB-PLATFORM", Name: "LinearBits Platform"},
		{ID: "c-noor", Code: "NOOR-SHOP", Name: "Noor Shop"},
		{ID: "c-totsy", Code: "TOTSY-JOY", Name: "Totsy Joy"},
	}, "fallback")
	if gotDefault != "c-noor" {
		t.Fatalf("defaultPlatformCompanyID = %q, want c-noor", gotDefault)
	}
	if got := defaultPlatformCompanyID([]CompanySummary{{ID: "c-sys", Code: "SYSTEM"}}, "fallback"); got != "c-sys" {
		t.Fatalf("defaultPlatformCompanyID(system only) = %q, want c-sys", got)
	}
}
