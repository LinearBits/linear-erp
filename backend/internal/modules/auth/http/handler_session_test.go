package authhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/session"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// nopSessions satisfies Sessions with no-op methods for focused handler tests.
type nopSessions struct{}

func (nopSessions) LoginFailureCount(context.Context, string) int { return 0 }

func (nopSessions) Login(context.Context, string, string, string, string, ...authtypes.LoginOptions) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) LoginWithVerifiedEmail(context.Context, string, string, string) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) LoginWithOIDCIdentity(context.Context, session.OIDCIdentity, string, string, ...authtypes.LoginOptions) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) Logout(context.Context, string, string, string) error { return nil }
func (nopSessions) LogoutWithRefreshToken(context.Context, string) error { return nil }
func (nopSessions) RefreshWithToken(context.Context, string, string) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) IssueRefreshSession(context.Context, string, string, string, string) (string, time.Duration, error) {
	return "", 0, nil
}
func (nopSessions) SwitchCompany(context.Context, string) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) SwitchActiveRole(context.Context, string) (*authtypes.LoginResult, error) {
	return nil, nil
}
func (nopSessions) WorkspaceDisplayName(context.Context, string) string { return "" }
func (nopSessions) ResolveSessionIdleTimeout(context.Context, string) authtypes.SessionIdlePolicy {
	return authtypes.SessionIdlePolicy{}
}
func (nopSessions) RevokeAllTenantTokens(context.Context, string) (int, error) {
	return 0, nil
}

type stubHandoffRefreshService struct {
	nopSessions
	issuedUserID   string
	issuedTenantID string
}

func (s *stubHandoffRefreshService) IssueRefreshSession(_ context.Context, userID, tenantID, _, _ string) (string, time.Duration, error) {
	s.issuedUserID = userID
	s.issuedTenantID = tenantID
	return "dest-host-refresh", time.Hour, nil
}

func assertRefreshCookies(t *testing.T, rec *httptest.ResponseRecorder, wantToken string) {
	t.Helper()
	cookies := rec.Result().Cookies()
	var sawRefresh, sawPresent bool
	for _, c := range cookies {
		if c.Name == refreshCookieName && c.Value == wantToken {
			sawRefresh = true
		}
		if c.Name == refreshPresentCookieName && c.Value == "1" {
			sawPresent = true
		}
	}
	if !sawRefresh || !sawPresent {
		t.Fatalf("expected destination-host refresh cookies, got %#v", cookies)
	}
}

func TestHandleRedeemHandoffCode_RejectsPlatformAdminOnTenantHost(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("pa-user", "", "platform-admin@linearbits.com", "platform_admin"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}

	h := NewAuthHandler(Deps{}, jwtMgr, nil).WithHandoffStore(store)

	body, _ := json.Marshal(map[string]string{"handoff_code": code})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	req.Host = "noor.localhost:8080"
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}

	var wrap struct {
		Error struct {
			ErrorCode int                    `json:"error_code"`
			Details   map[string]interface{} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrap); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if wrap.Error.ErrorCode != apperr.ErrCodePlatformAdminWrongSurface {
		t.Fatalf("error_code=%d want %d", wrap.Error.ErrorCode, apperr.ErrCodePlatformAdminWrongSurface)
	}
}

func TestHandleRedeemHandoffCode_RejectsSetupAdminOnTenantHost(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("setup-user", "", "setup@linearbits.com", "setup_admin"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}

	h := NewAuthHandler(Deps{}, jwtMgr, nil).WithHandoffStore(store)

	body, _ := json.Marshal(map[string]string{"handoff_code": code})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	req.Host = "noor.localhost:8080"
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestHandleRedeemHandoffCode_AllowsTenantUserOnTenantHost(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("tenant-user", "t1", "user@example.com", "tenant_admin"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}

	refreshSvc := &stubHandoffRefreshService{}
	h := NewAuthHandler(Deps{Sessions: refreshSvc}, jwtMgr, nil).WithHandoffStore(store).WithAppInfo("test-app", "development")

	body, _ := json.Marshal(map[string]string{"handoff_code": code})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	req.Host = "noor.localhost:8080"
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if refreshSvc.issuedUserID != "tenant-user" || refreshSvc.issuedTenantID != "t1" {
		t.Fatalf("IssueRefreshSession user=%q tenant=%q", refreshSvc.issuedUserID, refreshSvc.issuedTenantID)
	}
	assertRefreshCookies(t, rec, "dest-host-refresh")
}

func TestHandleRedeemHandoffCode_AllowsPlatformAdminOnAdminHost(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("pa-user", "", "platform-admin@linearbits.com", "platform_admin"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}

	refreshSvc := &stubHandoffRefreshService{}
	h := NewAuthHandler(Deps{Sessions: refreshSvc}, jwtMgr, nil).WithHandoffStore(store).WithAppInfo("test-app", "development")

	body, _ := json.Marshal(map[string]string{"handoff_code": code})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	req.Host = "admin.localhost:8080"
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if refreshSvc.issuedUserID != "pa-user" {
		t.Fatalf("IssueRefreshSession user=%q", refreshSvc.issuedUserID)
	}
	assertRefreshCookies(t, rec, "dest-host-refresh")
}

// The admin host signs in platform operators only: a workspace account or a
// pre-onboarding setup_admin redeeming a handoff there gets no session.
func TestHandleRedeemHandoffCode_RejectsNonOperatorsOnAdminHost(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	for _, c := range []struct{ user, tenant, role string }{
		{"tenant-user", "t1", "tenant_admin"},
		{"setup-user", "", "setup_admin"},
	} {
		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(c.user, c.tenant, c.user+"@example.com", c.role))
		if err != nil {
			t.Fatalf("GenerateToken: %v", err)
		}
		store := platformauth.NewHandoffCodeStore(nil)
		code, err := store.Create(context.Background(), token)
		if err != nil {
			t.Fatalf("Create handoff: %v", err)
		}
		refreshSvc := &stubHandoffRefreshService{}
		h := NewAuthHandler(Deps{Sessions: refreshSvc}, jwtMgr, nil).WithHandoffStore(store).WithAppInfo("test-app", "development")

		body, _ := json.Marshal(map[string]string{"handoff_code": code})
		req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
		req.Host = "admin.localhost:8080"
		rec := httptest.NewRecorder()
		h.HandleRedeemHandoffCode(rec, req)

		if rec.Code != http.StatusForbidden || refreshSvc.issuedUserID != "" {
			t.Fatalf("%s: status=%d issued=%q, want 403 and no session", c.role, rec.Code, refreshSvc.issuedUserID)
		}
	}
}

type recordingSessionLogoutSvc struct {
	nopSessions
	refreshToken string
}

func (s *recordingSessionLogoutSvc) LogoutWithRefreshToken(_ context.Context, refreshToken string) error {
	s.refreshToken = refreshToken
	return nil
}

func TestHandleSessionLogout_RevokesViaRefreshCookie(t *testing.T) {
	svc := &recordingSessionLogoutSvc{}
	h := NewAuthHandler(Deps{Sessions: svc}, nil, nil).WithAppInfo("test-app", "development")

	req := httptest.NewRequest(http.MethodPost, "/auth/session-logout", nil)
	req.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "rt-test"})
	rec := httptest.NewRecorder()

	h.HandleSessionLogout(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if svc.refreshToken != "rt-test" {
		t.Fatalf("LogoutWithRefreshToken token=%q want rt-test", svc.refreshToken)
	}
}

// A caller that keeps the access token in memory redeems with
// refresh_cookie false: it gets the token, and no refresh session or cookie
// is left behind on its origin.
func TestHandleRedeemHandoffCode_WithoutRefreshCookie(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("tenant-user", "t1", "user@example.com", "manager"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}
	refreshSvc := &stubHandoffRefreshService{}
	h := NewAuthHandler(Deps{Sessions: refreshSvc}, jwtMgr, nil).WithHandoffStore(store).WithAppInfo("test-app", "development")

	body, _ := json.Marshal(map[string]any{"handoff_code": code, "refresh_cookie": false})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	req.Host = "api.localhost:8080"
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want %d body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Data.AccessToken != token {
		t.Fatalf("access_token missing from %s", rec.Body.String())
	}
	if refreshSvc.issuedUserID != "" {
		t.Fatalf("IssueRefreshSession called for user %q", refreshSvc.issuedUserID)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("expected no cookies, got %#v", cookies)
	}
}

type fixedStatusChecker struct {
	active bool
	err    error
}

func (c fixedStatusChecker) IsUserActive(context.Context, string, string) (bool, error) {
	return c.active, c.err
}

func TestHandleRedeemHandoffCode_RejectsInactiveAccount(t *testing.T) {
	saved := platformauth.GetUserStatusChecker()
	t.Cleanup(func() { platformauth.SetUserStatusChecker(saved) })
	platformauth.SetUserStatusChecker(fixedStatusChecker{active: false})

	jwtMgr := platformauth.NewJWTManager("handoff-test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("suspended-user", "t1", "user@example.com", "manager"))
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	store := platformauth.NewHandoffCodeStore(nil)
	code, err := store.Create(context.Background(), token)
	if err != nil {
		t.Fatalf("Create handoff: %v", err)
	}
	refreshSvc := &stubHandoffRefreshService{}
	h := NewAuthHandler(Deps{Sessions: refreshSvc}, jwtMgr, nil).WithHandoffStore(store)

	body, _ := json.Marshal(map[string]string{"handoff_code": code})
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	h.HandleRedeemHandoffCode(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401 body=%s", rec.Code, rec.Body.String())
	}
	if refreshSvc.issuedUserID != "" {
		t.Fatalf("IssueRefreshSession called for inactive user %q", refreshSvc.issuedUserID)
	}
}
