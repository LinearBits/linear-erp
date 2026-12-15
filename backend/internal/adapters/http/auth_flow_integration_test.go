package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	"github.com/LinearBits/linear-erp/internal/modules/auth/session"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubAuthServiceForIntegration struct {
	users map[string]*types.User
}

func newStubAuthForIntegration() *stubAuthServiceForIntegration {
	return &stubAuthServiceForIntegration{users: make(map[string]*types.User)}
}

func (s *stubAuthServiceForIntegration) Login(
	_ context.Context,
	email, password, _, _ string,
	_ ...types.LoginOptions,
) (*types.LoginResult, error) {
	u, ok := s.users[email]
	if !ok || password != "correct-password" {
		return nil, &stubAuthError{msg: "invalid_credentials"}
	}
	return &types.LoginResult{AccessToken: "test-token-for-" + u.ID, User: u}, nil
}

func (s *stubAuthServiceForIntegration) LoginWithOIDCIdentity(
	_ context.Context,
	identity session.OIDCIdentity,
	_, _ string,
	_ ...types.LoginOptions,
) (*types.LoginResult, error) {
	u, ok := s.users[identity.Email]
	if !ok {
		return nil, &stubAuthError{msg: "invalid_credentials"}
	}
	return &types.LoginResult{AccessToken: "test-token-for-" + u.ID, User: u}, nil
}

const stubRefreshToken = "stub-refresh-token"

func (s *stubAuthServiceForIntegration) RefreshWithToken(
	_ context.Context,
	refreshToken, _ string,
) (*types.LoginResult, error) {
	if refreshToken != stubRefreshToken {
		return nil, &stubAuthError{msg: "invalid_refresh_token"}
	}
	for _, u := range s.users {
		return &types.LoginResult{
			AccessToken:      "refreshed-token-for-" + u.ID,
			RefreshToken:     stubRefreshToken,
			RefreshExpiresIn: 7 * 24 * time.Hour,
			User:             u,
		}, nil
	}
	return nil, &stubAuthError{msg: "invalid_refresh_token"}
}

func (s *stubAuthServiceForIntegration) GetCurrentUser(_ context.Context, userID string) (*types.User, error) {
	for _, u := range s.users {
		if u.ID == userID {
			return u, nil
		}
	}
	return nil, &stubAuthError{msg: "user_not_found"}
}

func (s *stubAuthServiceForIntegration) UpdateCurrentUser(
	_ context.Context,
	userID string,
	req types.UpdateCurrentUserRequest,
) (*types.User, error) {
	for _, u := range s.users {
		if u.ID == userID {
			if req.FullName != "" {
				u.FullName = req.FullName
			}
			return u, nil
		}
	}
	return nil, &stubAuthError{msg: "user_not_found"}
}

func (s *stubAuthServiceForIntegration) IssueRefreshSession(
	_ context.Context,
	userID, tenantID, _, _ string,
) (string, time.Duration, error) {
	return "refresh-session-for-" + userID + "-" + tenantID, time.Hour, nil
}

func (s *stubAuthServiceForIntegration) SetDeveloperMode(context.Context, string, bool) error {
	return nil
}

func (s *stubAuthServiceForIntegration) ChangePassword(context.Context, string, string, string) error {
	return nil
}

func (s *stubAuthServiceForIntegration) Logout(context.Context, string, string, string) error {
	return nil
}

func (s *stubAuthServiceForIntegration) LogoutWithRefreshToken(context.Context, string) error {
	return nil
}
func (s *stubAuthServiceForIntegration) SwitchCompany(context.Context, string) (*types.LoginResult, error) {
	return &types.LoginResult{AccessToken: "switched-token"}, nil
}

type stubAuthError struct{ msg string }

func (e *stubAuthError) Error() string { return e.msg }

func (s *stubAuthServiceForIntegration) Status(context.Context, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthServiceForIntegration) Begin(context.Context, string) (*types.MFAEnrollmentBeginResponse, error) {
	return &types.MFAEnrollmentBeginResponse{}, nil
}

func (s *stubAuthServiceForIntegration) Confirm(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthServiceForIntegration) Disable(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthServiceForIntegration) RegenerateRecoveryCodes(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

func (s *stubAuthServiceForIntegration) LoginFailureCount(context.Context, string) int {
	return 0
}

func (s *stubAuthServiceForIntegration) ResolveSessionIdleTimeout(context.Context, string) types.SessionIdlePolicy {
	return types.SessionIdlePolicy{}
}

func (s *stubAuthServiceForIntegration) LoginWithVerifiedEmail(context.Context, string, string, string) (*types.LoginResult, error) {
	return &types.LoginResult{}, nil
}

func (s *stubAuthServiceForIntegration) RevokeAllTenantTokens(_ context.Context, _ string) (int, error) {
	return 0, nil
}

func (s *stubAuthServiceForIntegration) SwitchActiveRole(context.Context, string) (*types.LoginResult, error) {
	return &types.LoginResult{AccessToken: "switched-role-token"}, nil
}

func (s *stubAuthServiceForIntegration) WorkspaceDisplayName(context.Context, string) string {
	return ""
}

func (s *stubAuthServiceForIntegration) BeginLogin(context.Context, string) (*types.MFAEnrollmentBeginResponse, error) {
	return &types.MFAEnrollmentBeginResponse{}, nil
}

func (s *stubAuthServiceForIntegration) ConfirmLogin(context.Context, string, string) (*types.MFAEnrollmentStatus, error) {
	return &types.MFAEnrollmentStatus{}, nil
}

// integrationHandlerDeps passes s for every service the auth handlers call.
func integrationHandlerDeps(s *stubAuthServiceForIntegration) authhttp.Deps {
	return authhttp.Deps{Sessions: s, MFA: s, Users: s, Credentials: s}
}

func TestAuthHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("login success returns token and user", func(t *testing.T) {
		svc := newStubAuthForIntegration()
		u := &types.User{
			ID:        "u-1",
			TenantID:  "t-1",
			Email:     "admin@test.com",
			FullName:  "Admin",
			Status:    "active",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		svc.users[u.Email] = u

		handler := authhttp.NewAuthHandler(integrationHandlerDeps(svc), nil, nil)
		body, _ := json.Marshal(map[string]string{"email": "admin@test.com", "password": "correct-password"})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.HandleLogin(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok || data["access_token"] == nil || data["access_token"] == "" {
			t.Error("expected access_token in data")
		}
	})

	t.Run("me requires auth", func(t *testing.T) {
		svc := newStubAuthForIntegration()
		u := &types.User{
			ID:        "u-1",
			TenantID:  "t-1",
			Email:     "admin@test.com",
			FullName:  "Admin",
			Status:    "active",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		svc.users[u.Email] = u

		handler := authhttp.NewAuthHandler(integrationHandlerDeps(svc), nil, nil)
		jwtMgr := platformauth.NewJWTManager("test-secret", time.Hour)
		authMW := platformhttp.AuthMiddleware(jwtMgr)

		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(u.ID, u.TenantID, u.Email, "tenant_admin"))
		if err != nil {
			t.Fatalf("generate token: %v", err)
		}

		r := chi.NewRouter()
		r.With(authMW).Get("/auth/me", handler.HandleMe)

		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("refresh returns new token", func(t *testing.T) {
		svc := newStubAuthForIntegration()
		u := &types.User{
			ID:        "u-1",
			TenantID:  "t-1",
			Email:     "admin@test.com",
			FullName:  "Admin",
			Status:    "active",
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		}
		svc.users[u.Email] = u

		handler := authhttp.NewAuthHandler(integrationHandlerDeps(svc), nil, nil)

		r := chi.NewRouter()
		r.Post("/auth/refresh", handler.HandleRefreshToken)

		body, _ := json.Marshal(map[string]string{"refresh_token": stubRefreshToken})
		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok || data["access_token"] == nil || data["access_token"] == "" {
			t.Error("expected access_token in data")
		}
	})
}
