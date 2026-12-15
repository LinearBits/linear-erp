package authhttp_test

import (
	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	"github.com/LinearBits/linear-erp/internal/modules/auth/session"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/demorequests"

	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/go-chi/chi/v5"
)

// stubAuthService implements the handler dependencies without a database.
type stubAuthService struct {
	users map[string]*types.User // keyed by email
	// Optional error overrides for branch coverage.
	loginErr          error
	changePasswordErr error
	getUserErr        error
	refreshErr        error
	lastSwitchCompany string
}

func newStubAuthService() *stubAuthService {
	return &stubAuthService{users: make(map[string]*types.User)}
}

func (s *stubAuthService) LoginFailureCount(context.Context, string) int { return 0 }

func (s *stubAuthService) Login(_ context.Context, email, password, _, _ string, _ ...types.LoginOptions) (*types.LoginResult, error) {
	if s.loginErr != nil {
		return nil, s.loginErr
	}
	u, ok := s.users[email]
	if !ok || password != "correct-password" {
		return nil, apperr.Unauthorized("invalid email or password")
	}
	return &types.LoginResult{
		AccessToken:      "test-token-for-" + u.ID,
		User:             u,
		RefreshToken:     "test-refresh",
		RefreshExpiresIn: 1 * time.Hour,
	}, nil
}

func (s *stubAuthService) LoginWithVerifiedEmail(_ context.Context, email, _, _ string) (*types.LoginResult, error) {
	u, ok := s.users[email]
	if !ok {
		return nil, apperr.Unauthorized("invalid email or password")
	}
	return &types.LoginResult{
		AccessToken:      "test-token-for-" + u.ID,
		User:             u,
		RefreshToken:     "test-refresh",
		RefreshExpiresIn: 1 * time.Hour,
	}, nil
}

func (s *stubAuthService) LoginWithOIDCIdentity(
	_ context.Context,
	identity session.OIDCIdentity,
	_, _ string,
	_ ...types.LoginOptions,
) (*types.LoginResult, error) {
	return s.LoginWithVerifiedEmail(context.Background(), identity.Email, "", "")
}

func (s *stubAuthService) RefreshWithToken(_ context.Context, _, _ string) (*types.LoginResult, error) {
	if s.refreshErr != nil {
		return nil, s.refreshErr
	}
	for _, u := range s.users {
		return &types.LoginResult{AccessToken: "new-token", User: u}, nil
	}
	return nil, errStub("invalid_refresh_token")
}

func (s *stubAuthService) IssueRefreshSession(_ context.Context, userID, tenantID, _, _ string) (string, time.Duration, error) {
	return "handoff-refresh-for-" + userID + "-" + tenantID, time.Hour, nil
}

func (s *stubAuthService) GetCurrentUser(_ context.Context, userID string) (*types.User, error) {
	if s.getUserErr != nil {
		return nil, s.getUserErr
	}
	for _, u := range s.users {
		if u.ID == userID {
			return u, nil
		}
	}
	return nil, errStub("user_not_found")
}

func (s *stubAuthService) UpdateCurrentUser(
	_ context.Context,
	userID string,
	req types.UpdateCurrentUserRequest,
) (*types.User, error) {
	for _, u := range s.users {
		if u.ID == userID {
			if req.FullName != "" {
				u.FullName = req.FullName
			}
			if req.FirstTimeExperienceDismissed != nil {
				u.FirstTimeExperienceDismissed = req.FirstTimeExperienceDismissed
			}
			return u, nil
		}
	}
	return nil, errStub("user_not_found")
}

func (s *stubAuthService) SetDeveloperMode(context.Context, string, bool) error { return nil }

func (s *stubAuthService) ChangePassword(_ context.Context, _, _, _ string) error {
	if s.changePasswordErr != nil {
		return s.changePasswordErr
	}
	return nil
}

func (s *stubAuthService) Logout(context.Context, string, string, string) error { return nil }

func (s *stubAuthService) LogoutWithRefreshToken(_ context.Context, _ string) error { return nil }

func (s *stubAuthService) RevokeAllTenantTokens(_ context.Context, _ string) (int, error) {
	return 0, nil
}

func (s *stubAuthService) ResolveSessionIdleTimeout(_ context.Context, _ string) types.SessionIdlePolicy {
	return types.SessionIdlePolicy{IdleTimeoutMinutes: 30}
}

func (s *stubAuthService) Status(context.Context, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthService) Begin(context.Context, string) (*types.MFAEnrollmentBeginResponse, error) {
	return &types.MFAEnrollmentBeginResponse{}, nil
}

func (s *stubAuthService) Confirm(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthService) Disable(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthService) RegenerateRecoveryCodes(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{Enrolled: true, RecoveryCodes: []string{"abcde-fghjk"}}, nil
}

func (s *stubAuthService) SwitchCompany(_ context.Context, companyID string) (*types.LoginResult, error) {
	s.lastSwitchCompany = companyID
	return &types.LoginResult{AccessToken: "switched-token", RefreshToken: "switched-refresh", RefreshExpiresIn: time.Hour}, nil
}

func (s *stubAuthService) SwitchActiveRole(context.Context, string) (*types.LoginResult, error) {
	return &types.LoginResult{AccessToken: "switched-role-token", RefreshToken: "switched-role-refresh", RefreshExpiresIn: time.Hour}, nil
}

func (s *stubAuthService) WorkspaceDisplayName(_ context.Context, workspace string) string {
	if workspace == "deltabakery" {
		return "Delta Bakery"
	}
	return ""
}

func (s *stubAuthService) BeginLogin(context.Context, string) (*types.MFAEnrollmentBeginResponse, error) {
	return &types.MFAEnrollmentBeginResponse{}, nil
}

func (s *stubAuthService) ConfirmLogin(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

// handlerDeps passes s for every service the handlers call.
func handlerDeps(s *stubAuthService) authhttp.Deps {
	return authhttp.Deps{Sessions: s, MFA: s, Users: s, Credentials: s}
}

type stubError string

func errStub(msg string) stubError { return stubError(msg) }
func (e stubError) Error() string  { return string(e) }

func seedStubUser(svc *stubAuthService) *types.User {
	u := &types.User{
		ID:        "user-001",
		TenantID:  "tenant-001",
		Email:     "admin@test.com",
		FullName:  "Admin",
		Status:    "active",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	svc.users[u.Email] = u
	return u
}

func TestLoginSuccess(t *testing.T) {
	svc := newStubAuthService()
	seedStubUser(svc)
	handler := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)

	body, _ := json.Marshal(map[string]string{
		"email":    "admin@test.com",
		"password": "correct-password",
	})

	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.HandleLogin(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	svc := newStubAuthService()
	seedStubUser(svc)
	handler := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)

	body, _ := json.Marshal(map[string]string{
		"email":    "admin@test.com",
		"password": "wrong-password",
	})

	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.HandleLogin(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMeWithAuth(t *testing.T) {
	svc := newStubAuthService()
	user := seedStubUser(svc)
	handler := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", 1*time.Hour)
	authMW := platformhttp.AuthMiddleware(jwtMgr)

	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(user.ID, user.TenantID, user.Email, "tenant_admin"))
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	r := chi.NewRouter()
	r.With(authMW).Get("/auth/me", handler.HandleMe)

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleLogin_DecodeError(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader([]byte(`{"email":}`)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleLogin(w, req)
	if w.Code != http.StatusBadRequest && w.Code != http.StatusInternalServerError {
		t.Fatalf("expected error status, got %d", w.Code)
	}
}

func TestAuthHandler_HandleLogin_MissingFields(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body, _ := json.Marshal(map[string]string{"email": "", "password": ""})
	req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleLogin(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAuthHandler_HandleLogin_AccountLocked(t *testing.T) {
	svc := newStubAuthService()
	svc.loginErr = &platformauth.AccountLockedError{RetryAfter: time.Minute}
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"email": "a@b.com", "password": "correct-password"})
	req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleLogin(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d: %s", w.Code, w.Body.String())
	}
	// The login page's countdown reads the wait from the body.
	if !strings.Contains(w.Body.String(), `"retry_after_seconds":60`) {
		t.Fatalf("the lockout answer must carry the wait in its details: %s", w.Body.String())
	}
}

func TestAuthHandler_HandleLogin_UserSuspended(t *testing.T) {
	svc := newStubAuthService()
	svc.loginErr = types.ErrUserSuspended
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"email": "a@b.com", "password": "correct-password"})
	req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleLogin(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
}

func TestAuthHandler_HandleMe_Unauthorized(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	w := httptest.NewRecorder()
	h.HandleMe(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuthHandler_HandleMe_ServiceError(t *testing.T) {
	svc := newStubAuthService()
	seedStubUser(svc)
	svc.getUserErr = apperr.Internal("db down", nil)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims("user-001", "tenant-001", "admin@test.com", "tenant_admin"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Get("/", h.HandleMe)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestAuthHandler_HandleUpdateMe(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	body, _ := json.Marshal(map[string]string{"full_name": "Updated"})
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Put("/", h.HandleUpdateMe)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleUpdateMe_AcceptsPageVisitsAndTableColumns(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	body, _ := json.Marshal(map[string]any{
		"full_name":     "WithPrefs",
		"page_visits":   map[string]int{"p": 1},
		"table_columns": map[string][]string{"grid": {"a"}},
		"pos_config":    map[string]any{"products_per_page": 30},
	})
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Put("/", h.HandleUpdateMe)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleUpdateMe_AcceptsFirstTimeExperienceDismissed(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	body, _ := json.Marshal(map[string]any{
		"first_time_experience_dismissed": true,
	})
	req := httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Put("/", h.HandleUpdateMe)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var wrap struct {
		Data types.User `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if wrap.Data.FirstTimeExperienceDismissed == nil || !*wrap.Data.FirstTimeExperienceDismissed {
		t.Fatalf(
			"expected first_time_experience_dismissed true in response, got %#v",
			wrap.Data.FirstTimeExperienceDismissed,
		)
	}
}

func TestAuthHandler_HandleChangePassword(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	body, _ := json.Marshal(map[string]string{"old_password": "a", "new_password": "b"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Post("/", h.HandleChangePassword)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestAuthHandler_HandleChangePassword_Err(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	svc.changePasswordErr = apperr.Unauthorized("bad old password")
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	body, _ := json.Marshal(map[string]string{"old_password": "a", "new_password": "b"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Use(platformhttp.AuthMiddleware(jwtMgr))
	r.Post("/", h.HandleChangePassword)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestAuthHandler_HandleLogout_Anonymous(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	w := httptest.NewRecorder()
	h.HandleLogout(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestAuthHandler_HandleLogout_WithJWT(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	jwtMgr := platformauth.NewJWTManager("test-secret-32-bytes-long-ok!!", time.Hour)
	h := authhttp.NewAuthHandler(handlerDeps(svc), jwtMgr, nil)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.HandleLogout(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

type errRevokeStore struct{}

func (errRevokeStore) IsRevoked(context.Context, string) (bool, error) { return false, nil }
func (errRevokeStore) Revoke(context.Context, string, time.Time) error {
	return apperr.Internal("revoke failed", nil)
}

func TestAuthHandler_HandleLogout_RevokeErrorLogged(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	jwtMgr := platformauth.NewJWTManagerWithRevocation("test-secret", time.Hour, errRevokeStore{})
	h := authhttp.NewAuthHandler(handlerDeps(svc), jwtMgr, nil)
	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.HandleLogout(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 despite revoke log, got %d", w.Code)
	}
}

func TestAuthHandler_HandleRefreshToken(t *testing.T) {
	svc := newStubAuthService()
	seedStubUser(svc)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"refresh_token": "tok"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleRefreshToken(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleRefreshToken_Empty(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body, _ := json.Marshal(map[string]string{"refresh_token": "  "})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleRefreshToken(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAuthHandler_HandleRefreshToken_InvalidToken(t *testing.T) {
	svc := newStubAuthService()
	svc.refreshErr = platformauth.ErrInvalidToken
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"refresh_token": "nope"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleRefreshToken(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
	clearedRefresh := false
	clearedPresent := false
	for _, c := range w.Result().Cookies() {
		if c.Name == authhttp.RefreshCookieName && c.MaxAge < 0 {
			clearedRefresh = true
		}
		if c.Name == authhttp.RefreshPresentCookieName && c.MaxAge < 0 {
			clearedPresent = true
		}
	}
	if !clearedRefresh || !clearedPresent {
		t.Fatalf("expected refresh cookies to be cleared on invalid token")
	}
}

func TestAuthHandler_HandleRefreshToken_ReusedTokenReturnsUnauthorized(t *testing.T) {
	svc := newStubAuthService()
	svc.refreshErr = apperr.Internal("refresh validation failed", types.ErrRefreshReuse)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"refresh_token": "reused-token"})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.HandleRefreshToken(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", w.Code, w.Body.String())
	}
	var response struct {
		Error struct {
			ErrorCode int `json:"error_code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error.ErrorCode != apperr.ErrCodeTokenExpired {
		t.Fatalf("error_code=%d, want %d", response.Error.ErrorCode, apperr.ErrCodeTokenExpired)
	}
}

func TestAuthHandler_HandlePublicSettings(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).WithAppInfo("X", "prod")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.HandlePublicSettings(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var wrap struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.Data["app_name"] != "X" {
		t.Fatalf("app_name: %v", wrap.Data["app_name"])
	}
}

// A workspace address shows the workspace's name; the main address does not.
func TestAuthHandler_HandlePublicSettings_WorkspaceName(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).WithAppInfo("X", "prod")
	name := func(hint string) any {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		if hint != "" {
			req.Header.Set("X-Tenant-Hint", hint)
		}
		w := httptest.NewRecorder()
		h.HandlePublicSettings(w, req)
		var wrap struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
			t.Fatal(err)
		}
		return wrap.Data["workspace_name"]
	}
	if got := name("deltabakery"); got != "Delta Bakery" {
		t.Fatalf("workspace_name = %v, want Delta Bakery", got)
	}
	if got := name(""); got != nil {
		t.Fatalf("main address workspace_name = %v, want none", got)
	}
}

func TestAuthHandler_HandlePublicSettings_OIDCEnabled(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).
		WithAppInfo("X", "prod").
		WithOIDCClient(oidcclient.NewClient(oidcclient.Config{
			Issuer:        "https://idp.example.com",
			ClientID:      "app",
			ClientSecret:  "secret",
			ProviderLabel: "Company SSO",
		}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.HandlePublicSettings(w, req)
	var wrap struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatal(err)
	}
	features, _ := wrap.Data["features"].(map[string]any)
	if features["oidc_enabled"] != true {
		t.Fatalf("oidc_enabled: %v", features["oidc_enabled"])
	}
	if features["oidc_provider_label"] != "Company SSO" {
		t.Fatalf("label: %v", features["oidc_provider_label"])
	}
}

func TestAuthHandler_HandlePublicSettings_DefaultName(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.HandlePublicSettings(w, req)
	var wrap struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &wrap)
	if wrap.Data["app_name"] != "ERP Escape" {
		t.Fatalf("default app_name: %v", wrap.Data["app_name"])
	}
}

// demoSink records saved demo requests; err fails the save.
type demoSink struct {
	saved []demorequests.Request
	err   error
}

func (d *demoSink) Save(_ context.Context, r demorequests.Request) error {
	if d.err != nil {
		return d.err
	}
	d.saved = append(d.saved, r)
	return nil
}

func TestAuthHandler_HandleDemoRequest(t *testing.T) {
	sink := &demoSink{}
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, audit.NullWriter{}).WithDemoRequestSink(sink)
	body := `{"name":" Alex ","email":"alex@example.com","company":"RetailCo","message":"Need demo"}`
	req := httptest.NewRequest(http.MethodPost, "/demo-request", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleDemoRequest(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d body=%s", w.Code, w.Body.String())
	}
	if len(sink.saved) != 1 || sink.saved[0].Name != "Alex" || sink.saved[0].Company != "RetailCo" || sink.saved[0].Message != "Need demo" {
		t.Fatalf("saved = %+v, want the trimmed request", sink.saved)
	}
}

// The visitor is told the request arrived only once it is stored.
func TestAuthHandler_HandleDemoRequest_NotStoredIsNotAccepted(t *testing.T) {
	post := func(h *authhttp.AuthHandler) int {
		req := httptest.NewRequest(http.MethodPost, "/demo-request", strings.NewReader(`{"name":"Alex","email":"alex@example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.HandleDemoRequest(w, req)
		return w.Code
	}
	base := func() *authhttp.AuthHandler {
		return authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, audit.NullWriter{})
	}
	if code := post(base()); code != http.StatusServiceUnavailable {
		t.Fatalf("no store: status %d, want 503", code)
	}
	if code := post(base().WithDemoRequestSink(&demoSink{err: errors.New("db down")})); code != http.StatusInternalServerError {
		t.Fatalf("failed save: status %d, want 500", code)
	}
}

// The limits are in characters: an Arabic company name within the limit takes
// twice as many bytes and must still be accepted.
func TestAuthHandler_HandleDemoRequest_CountsCharactersNotBytes(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, audit.NullWriter{}).WithDemoRequestSink(&demoSink{})
	post := func(company string) int {
		body, _ := json.Marshal(map[string]string{"name": "Alex", "email": "alex@example.com", "company": company})
		req := httptest.NewRequest(http.MethodPost, "/demo-request", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.HandleDemoRequest(w, req)
		return w.Code
	}
	if code := post(strings.Repeat("ش", 150)); code != http.StatusAccepted {
		t.Fatalf("a 150-character Arabic company name: status %d, want 202", code)
	}
	if code := post(strings.Repeat("ش", 201)); code != http.StatusBadRequest {
		t.Fatalf("a 201-character company name: status %d, want 400", code)
	}
}

func TestAuthHandler_HandleDemoRequest_Validation(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, audit.NullWriter{})
	req := httptest.NewRequest(http.MethodPost, "/demo-request", strings.NewReader(`{"name":"","email":""}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleDemoRequest(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAuthHandler_LoginSuccess_WithAuditWriter(t *testing.T) {
	svc := newStubAuthService()
	u := seedStubUser(svc)
	u.DefaultCompanyID = "co-1"
	repo := testutil.NewMockEntityRepository()
	pool := audit.NewWorkerPool(repo, 1, 8)
	pool.Start()
	t.Cleanup(func() { _ = pool.Shutdown(context.Background()) })
	aw := audit.NewWriter(repo, pool)
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, aw)
	body, _ := json.Marshal(map[string]string{"email": u.Email, "password": "correct-password"})
	req := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleLogin(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestAuthHandler_HandleMe_Impersonator(t *testing.T) {
	svc := newStubAuthService()
	user := seedStubUser(svc)
	handler := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	jwtMgr := platformauth.NewJWTManager("test-secret", 1*time.Hour)

	token, _ := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(user.ID, user.TenantID, user.Email, "platform_admin"))

	// Simulate impersonation scope in context
	scope := tenant.Scope{
		TenantID:         user.TenantID,
		UserID:           user.ID,
		ImpersonatorID:   "admin-123",
		ImpersonatorRole: "platform_admin",
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	// Inject scope and claims
	ctx := tenant.WithScope(req.Context(), scope)
	ctx = platformhttp.WithClaimsForTest(ctx, &claims.Claims{UserID: user.ID})
	req = req.WithContext(ctx)

	w := httptest.NewRecorder()
	handler.HandleMe(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var wrap struct {
		Data types.User `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatal(err)
	}

	if wrap.Data.ImpersonatorID != "admin-123" || wrap.Data.ImpersonatorRole != "platform_admin" {
		t.Fatalf(
			"expected impersonator fields, got ID=%s, Role=%s",
			wrap.Data.ImpersonatorID,
			wrap.Data.ImpersonatorRole,
		)
	}
}

func TestAuthHandler_HandleLogin_Impersonator(t *testing.T) {
	svc := newStubAuthService()
	user := seedStubUser(svc)
	handler := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)

	body, _ := json.Marshal(map[string]string{
		"email":    user.Email,
		"password": "correct-password",
	})

	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	// Simulate impersonator scope from middleware
	scope := tenant.Scope{
		ImpersonatorID:   "admin-456",
		ImpersonatorRole: "setup_admin",
	}
	req = req.WithContext(tenant.WithScope(req.Context(), scope))

	w := httptest.NewRecorder()
	handler.HandleLogin(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var res types.LoginResponse
	// Unwrap from generic JSON response wrapper if exists
	var raw map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(raw["data"])
	if err := json.Unmarshal(data, &res); err != nil {
		t.Fatal(err)
	}

	if res.User.ImpersonatorID != "admin-456" || res.User.ImpersonatorRole != "setup_admin" {
		t.Fatalf(
			"expected impersonator fields in login response, got ID=%s, Role=%s",
			res.User.ImpersonatorID,
			res.User.ImpersonatorRole,
		)
	}
}

// Only a bare address an operator can reply to is stored, and a request that
// fills the hidden field (a form-filling script) is acknowledged but not kept.
func TestAuthHandler_HandleDemoRequest_PlainAddressAndHoneypot(t *testing.T) {
	sink := &demoSink{}
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, audit.NullWriter{}).WithDemoRequestSink(sink)
	post := func(body string) int {
		req := httptest.NewRequest(http.MethodPost, "/demo-request", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.HandleDemoRequest(w, req)
		return w.Code
	}
	for _, email := range []string{"Alex <alex@example.com>", "alex@localhost", "alex@example.", "alex"} {
		body, _ := json.Marshal(map[string]string{"name": "Alex", "email": email})
		if code := post(string(body)); code != http.StatusBadRequest {
			t.Fatalf("email %q: status %d, want 400", email, code)
		}
	}
	if code := post(`{"name":"Bot","email":"bot@example.com","website":"https://spam.example"}`); code != http.StatusAccepted {
		t.Fatalf("honeypot request: status %d, want 202", code)
	}
	if len(sink.saved) != 0 {
		t.Fatalf("stored %d requests, want none", len(sink.saved))
	}
	if code := post(`{"name":"Alex","email":"alex@shop.example","website":""}`); code != http.StatusAccepted || len(sink.saved) != 1 {
		t.Fatalf("real request: status %d, stored %d", code, len(sink.saved))
	}
}
