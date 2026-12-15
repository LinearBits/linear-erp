package session

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type oidcMFARepo struct {
	companyScopedResolverRepo
	user  *authtypes.User
	links int
}

func (r *oidcMFARepo) FindByOIDCSubject(context.Context, string, string) (*authtypes.User, error) {
	return nil, authtypes.ErrUserNotFound
}
func (r *oidcMFARepo) FindByEmail(context.Context, string) (*authtypes.User, error) {
	return r.user, nil
}
func (r *oidcMFARepo) FindByIDForAuth(_ context.Context, id string) (*authtypes.User, error) {
	if id != r.user.ID {
		return nil, authtypes.ErrUserNotFound
	}
	return r.user, nil
}
func (r *oidcMFARepo) LinkOIDCIdentity(context.Context, string, string, string) error {
	r.links++
	return nil
}
func (*oidcMFARepo) UpdateLastLogin(context.Context, string) error              { return nil }
func (*oidcMFARepo) GetTenantLifecycle(context.Context, string) (string, error) { return "active", nil }
func (*oidcMFARepo) GetTenantMFAEnforcement(context.Context, string) (string, error) {
	return "off", nil
}

func oidcMFAService(t *testing.T, enrolled bool) (*Service, *oidcMFARepo, *stubSessionLockout) {
	t.Helper()
	approval.SetSigningSecret("oidc-mfa-test-secret")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	repo := &oidcMFARepo{user: &authtypes.User{
		ID: "user-1", TenantID: "tenant-1", Email: "sso@example.com", Status: "active", DefaultCompanyID: "company-1",
	}}
	lockout := &stubSessionLockout{}
	svc := newTestService(Deps{
		Users:   repo,
		Lockout: lockout,
		JWT:     platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour),
		MFA: &fakeMFA{
			twoFactorEnabled: func(context.Context, *authtypes.User, string) bool { return enrolled },
			verifyToken: func(_ context.Context, _ *authtypes.User, _ string, code string) bool {
				return code == "123456"
			},
		},
	})
	return svc, repo, lockout
}

func oidcLogin(svc *Service) (*authtypes.LoginResult, error) {
	return svc.LoginWithOIDCIdentity(context.Background(),
		OIDCIdentity{Issuer: "https://idp.example.com", Subject: "sub-1", Email: "sso@example.com"},
		"", "tenant-1", authtypes.LoginOptions{Channel: "web", OIDCEmailVerified: true})
}

func TestOIDCLoginRequiresEnrolledMFA(t *testing.T) {
	svc, repo, lockout := oidcMFAService(t, true)

	res, err := oidcLogin(svc)
	if res != nil || !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("SSO sign-in of an MFA account = %+v, %v; want mfa_required", res, err)
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("not an app error: %v", err)
	}
	details, _ := appErr.Details.(map[string]any)
	challenge, _ := details["mfa_challenge"].(string)
	if details["reason"] != OIDCMFARequiredReason || challenge == "" {
		t.Fatalf("details = %v", appErr.Details)
	}
	if repo.links != 0 {
		t.Fatal("the SSO identity was linked before MFA passed")
	}

	ctx := context.Background()
	if _, err := svc.CompleteOIDCMFA(ctx, challenge, "000000", "", "tenant-1", authtypes.LoginOptions{}); err == nil {
		t.Fatal("a wrong code finished the sign-in")
	}
	if lockout.failures != 1 {
		t.Fatalf("wrong code counted %d failures, want 1", lockout.failures)
	}
	if _, err := svc.CompleteOIDCMFA(ctx, challenge+"x", "123456", "", "tenant-1", authtypes.LoginOptions{}); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("tampered challenge = %v, want 401", err)
	}

	res, err = svc.CompleteOIDCMFA(ctx, challenge, "123456", "", "tenant-1", authtypes.LoginOptions{Channel: "web"})
	if err != nil || res == nil || res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("CompleteOIDCMFA = %+v, %v", res, err)
	}
	if repo.links != 1 {
		t.Fatalf("links = %d, want the SSO identity linked once after MFA", repo.links)
	}
	if lockout.failures != 0 {
		t.Fatal("a completed sign-in must reset the lockout counter")
	}
	if _, err := svc.CompleteOIDCMFA(ctx, challenge, "123456", "", "tenant-1", authtypes.LoginOptions{}); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("reused challenge = %v, want 401", err)
	}
}

func TestOIDCLoginWithoutMFASignsInDirectly(t *testing.T) {
	svc, repo, _ := oidcMFAService(t, false)
	res, err := oidcLogin(svc)
	if err != nil || res == nil || res.AccessToken == "" {
		t.Fatalf("SSO sign-in = %+v, %v", res, err)
	}
	if repo.links != 1 {
		t.Fatalf("links = %d", repo.links)
	}
}

func TestLoginWithVerifiedEmailRefusesMFAAccount(t *testing.T) {
	svc, _, _ := oidcMFAService(t, true)
	res, err := svc.LoginWithVerifiedEmail(context.Background(), "sso@example.com", "", "tenant-1")
	if res != nil || !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("LoginWithVerifiedEmail of an MFA account = %+v, %v; want mfa_required", res, err)
	}
}
