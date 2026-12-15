package auth

import (
	"github.com/LinearBits/linear-erp/internal/modules/auth/session"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"encoding/json"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// LoginWithVerifiedEmail must resolve roles from ERP user_roles (same path as password login),
// not from any external IdP claims — OIDC only supplies a verified email address.
func TestServices_LoginWithVerifiedEmail_UsesERPUserRole(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "sso@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"sso@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	passwordResult, err := svc.Session.Login(ctx, "sso@example.com", "pass123", "", "tenant-1")
	if err != nil {
		t.Fatalf("password Login: %v", err)
	}

	oidcResult, err := svc.Session.LoginWithVerifiedEmail(ctx, "sso@example.com", "", "tenant-1")
	if err != nil {
		t.Fatalf("LoginWithVerifiedEmail: %v", err)
	}

	if oidcResult.AccessToken == "" || oidcResult.User == nil {
		t.Fatal("expected OIDC login result with token and user")
	}

	passwordRole := sessionRoleType(t, passwordResult)
	oidcRole := sessionRoleType(t, oidcResult)
	if passwordRole != "manager" || oidcRole != "manager" {
		t.Fatalf("expected manager from user_roles; password=%q oidc=%q", passwordRole, oidcRole)
	}
	if passwordRole != oidcRole {
		t.Fatalf("OIDC login must match password login role resolution; password=%q oidc=%q", passwordRole, oidcRole)
	}
}

func TestServices_LoginWithVerifiedEmail_RejectsUnknownEmail(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubUserRepo{
		usersByID:    map[string]*types.User{},
		usersByEmail: map[string]*types.User{},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	_, err := svc.Session.LoginWithVerifiedEmail(ctx, "unknown@example.com", "", "")
	if !errors.Is(err, types.ErrInvalidCredentials) {
		t.Fatalf("expected types.ErrInvalidCredentials; got %v", err)
	}
}

func TestServices_LoginWithOIDCIdentity_RejectsPlatformAdminOnTenantSurface(t *testing.T) {
	ctx := context.Background()
	user := &types.User{
		ID:       "platform-admin-1",
		Email:    "platform-admin@example.com",
		Status:   "active",
		RoleType: "platform_admin",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"platform-admin-1": user},
		usersByEmail:  map[string]*types.User{"platform-admin@example.com": user},
		rolesByUserID: map[string]string{"platform-admin-1": "platform_admin"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	_, err := svc.Session.LoginWithOIDCIdentity(
		ctx,
		session.OIDCIdentity{Issuer: "https://idp.example.com/", Subject: "subject-1", Email: "platform-admin@example.com"},
		"",
		"",
		types.LoginOptions{Channel: "web", IsAdminSurface: false, OIDCEmailVerified: true},
	)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.ErrorCode != apperr.ErrCodePlatformAdminWrongSurface {
		t.Fatalf("expected platform-admin wrong-surface error; got %v", err)
	}
}

func TestServices_LoginWithVerifiedEmail_RejectsSuspendedUser(t *testing.T) {
	ctx := context.Background()
	user := &types.User{
		ID:       "user-1",
		TenantID: "tenant-1",
		Email:    "suspended@example.com",
		Status:   "suspended",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"suspended@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	_, err := svc.Session.LoginWithVerifiedEmail(ctx, "suspended@example.com", "", "tenant-1")
	if !errors.Is(err, types.ErrUserSuspended) {
		t.Fatalf("expected types.ErrUserSuspended; got %v", err)
	}
}

func sessionRoleType(t *testing.T, result *types.LoginResult) string {
	t.Helper()
	if result == nil || result.User == nil {
		t.Fatal("missing login user")
	}
	if len(result.User.CurrentSession) == 0 {
		return result.User.RoleType
	}
	var session struct {
		RoleType string `json:"role_type"`
	}
	if err := json.Unmarshal(result.User.CurrentSession, &session); err != nil {
		t.Fatalf("parse current_session: %v", err)
	}
	if session.RoleType != "" {
		return session.RoleType
	}
	return result.User.RoleType
}
