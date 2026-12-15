package session

import (
	"context"
	"errors"
	"net/http"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestEnforceLoginMFA_TenantEnforcementAll(t *testing.T) {
	svc := &Service{
		userRepo: mfaEnforcementUsers(func(tenantID string) string {
			if tenantID == "t1" {
				return "all"
			}
			return "off"
		}),
		mfa: &fakeMFA{},
	}
	user := &authtypes.User{ID: "u1", TenantID: "t1"}
	identity := &Identity{Role: "member", TenantID: "t1"}

	err := svc.enforceLoginMFA(context.Background(), user, identity, "t1", "user@example.com", authtypes.LoginOptions{})
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("expected authtypes.ErrMFARequired for tenant all enforcement, got %v", err)
	}
}

// The system lookup's tenant (id, name, is_active, host, timestamps) has no
// mfa_enforcement: the policy is the stored one.
func TestEnforceLoginMFA_ReadsThePolicyTheTenantLookupDoesNotCarry(t *testing.T) {
	svc := &Service{
		tenants: &fakeTenants{getTenant: func(_ context.Context, tenantID string) (map[string]any, error) {
			return map[string]any{"id": tenantID, "name": "Acme", "is_active": true, "host": "acme"}, nil
		}},
		userRepo: mfaEnforcementUsers(func(string) string { return "all" }),
		mfa:      &fakeMFA{},
	}
	err := svc.enforceLoginMFA(context.Background(), &authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"}, "t1", "user@example.com", authtypes.LoginOptions{})
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("expected authtypes.ErrMFARequired for an enforcing tenant, got %v", err)
	}
}

// A policy that cannot be read refuses the sign-in: answering "off" would let a
// not-yet-enrolled user of an enforcing tenant in.
func TestEnforceLoginMFA_PolicyLookupFailureRefusesSignIn(t *testing.T) {
	svc := &Service{
		userRepo: &fakeUserRepo{getTenantMFAEnforcement: func(context.Context, string) (string, error) {
			return "", errors.New("connection reset")
		}},
		mfa: &fakeMFA{},
	}
	err := svc.enforceLoginMFA(context.Background(), &authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"}, "t1", "user@example.com", authtypes.LoginOptions{})
	if err == nil || errors.Is(err, authtypes.ErrMFARequired) || apperr.HTTPStatus(err) != http.StatusInternalServerError {
		t.Fatalf("expected an internal error, got %v", err)
	}
}

func TestEnforceLoginMFA_TenantEnforcementAdminsOnly(t *testing.T) {
	svc := &Service{
		userRepo: mfaEnforcementUsers(func(tenantID string) string {
			if tenantID == "t1" {
				return "admins"
			}
			return "off"
		}),
		mfa: &fakeMFA{},
	}
	user := &authtypes.User{ID: "u1", TenantID: "t1"}

	t.Run("admin required", func(t *testing.T) {
		identity := &Identity{Role: "tenant_admin", TenantID: "t1"}
		err := svc.enforceLoginMFA(context.Background(), user, identity, "t1", "admin@example.com", authtypes.LoginOptions{})
		if !errors.Is(err, authtypes.ErrMFARequired) {
			t.Fatalf("expected authtypes.ErrMFARequired for admin role, got %v", err)
		}
	})

	t.Run("member skipped", func(t *testing.T) {
		identity := &Identity{Role: "member", TenantID: "t1"}
		err := svc.enforceLoginMFA(context.Background(), user, identity, "t1", "user@example.com", authtypes.LoginOptions{})
		if err != nil {
			t.Fatalf("expected no MFA for non-admin member, got %v", err)
		}
	})
}

func TestEnforceLoginMFA_DisableFlagIgnoredInTestEnv(t *testing.T) {
	t.Setenv("AUTH_DISABLE_MFA", "1")
	t.Setenv("APP_ENV", "test")

	svc := &Service{
		userRepo: mfaEnforcementUsers(func(string) string { return "all" }),
		mfa:      &fakeMFA{},
	}

	err := svc.enforceLoginMFA(
		context.Background(),
		&authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"},
		"t1",
		"user@example.com",
		authtypes.LoginOptions{},
	)
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("expected MFA to remain required in test, got %v", err)
	}
}

func TestEnforceLoginMFA_DisableFlagIgnoredOutsideDev(t *testing.T) {
	t.Setenv("AUTH_DISABLE_MFA", "1")
	t.Setenv("APP_ENV", "production")

	svc := &Service{
		userRepo: mfaEnforcementUsers(func(string) string { return "all" }),
		mfa:      &fakeMFA{},
	}

	err := svc.enforceLoginMFA(
		context.Background(),
		&authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"},
		"t1",
		"user@example.com",
		authtypes.LoginOptions{},
	)
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("expected MFA to remain required in production, got %v", err)
	}
}

func TestEnforceLoginMFA_DisableFlagAllowedInDev(t *testing.T) {
	t.Setenv("AUTH_DISABLE_MFA", "1")
	t.Setenv("APP_ENV", "development")

	svc := &Service{
		userRepo: mfaEnforcementUsers(func(string) string { return "all" }),
		mfa:      &fakeMFA{},
	}

	err := svc.enforceLoginMFA(
		context.Background(),
		&authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"},
		"t1",
		"user@example.com",
		authtypes.LoginOptions{},
	)
	if err != nil {
		t.Fatalf("expected dev disable flag to bypass MFA, got %v", err)
	}
}

func TestEnforceLoginMFA_EnrollmentRequiredCarriesEnrollmentToken(t *testing.T) {
	svc := &Service{
		userRepo: mfaEnforcementUsers(func(string) string { return "all" }),
		mfa: &fakeMFA{
			issueEnrollmentToken: func(_ context.Context, user *authtypes.User, tenantID string) string {
				return tenantID + ":tok-for-" + user.ID
			},
		},
	}
	err := svc.enforceLoginMFA(context.Background(), &authtypes.User{ID: "u1", TenantID: "t1"},
		&Identity{Role: "member", TenantID: "t1"}, "t1", "user@example.com", authtypes.LoginOptions{})
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("want authtypes.ErrMFARequired, got %v", err)
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("want AppError, got %T", err)
	}
	details, _ := appErr.Details.(map[string]any)
	if details["reason"] != MFAEnrollmentRequiredReason || details["enrollment_token"] != "t1:tok-for-u1" {
		t.Fatalf("details = %#v", appErr.Details)
	}
}

// On the apex domain the host carries no tenant, but the login signs into the
// user's tenant: its MFA policy and the user's enrollment there still apply.
func TestEnforceLoginMFA_ApexLoginUsesResolvedTenant(t *testing.T) {
	var checkedTenant string
	svc := &Service{
		userRepo: mfaEnforcementUsers(func(tenantID string) string {
			if tenantID == "t1" {
				return "all"
			}
			return "off"
		}),
		mfa: &fakeMFA{
			twoFactorEnabled: func(_ context.Context, _ *authtypes.User, tenantID string) bool {
				checkedTenant = tenantID
				return false
			},
		},
	}
	user := &authtypes.User{ID: "u1"}
	identity := &Identity{Role: "member", TenantID: "t1"}

	err := svc.enforceLoginMFA(context.Background(), user, identity, "", "user@example.com", authtypes.LoginOptions{})
	if !errors.Is(err, authtypes.ErrMFARequired) {
		t.Fatalf("expected the tenant's MFA policy on an apex login, got %v", err)
	}
	if checkedTenant != "t1" {
		t.Fatalf("enrollment was checked for tenant %q, want t1", checkedTenant)
	}
}
