package mfa

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// enrollUnder stores an active authenticator for userID in the preferences of
// tenantID, as enrollment does, and returns its seed.
func enrollUnder(t *testing.T, repo *mfaTestUserRepo, tenantID, userID string) string {
	t.Helper()
	key, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: userID})
	if err != nil {
		t.Fatal(err)
	}
	repo.prefs.byKey[prefKey(tenantID, userID)] = &types.UserPreferences{
		TenantID: tenantID, UserID: userID,
		SecuritySettings: mustJSON(map[string]any{
			keyTwoFactor:  true,
			keyTOTPSecret: sealTestSecret(userID, key.Secret()),
		}),
	}
	return key.Secret()
}

// Sign-in must find the authenticator where enrollment stored it. It used to
// read only the preferences of the tenant being signed in to, so these
// accounts signed in with the password alone.
func TestLoginFindsAuthenticatorWhereEnrollmentStoredIt(t *testing.T) {
	cases := []struct {
		name          string
		user          *types.User
		storedUnder   string
		loginTenantID string
		noTenantRoles bool
	}{
		{
			// A platform operator has no tenant: enrollment (signed in, role
			// on the context) stores under the platform pseudo-tenant.
			name:          "platform operator",
			user:          &types.User{ID: "op1", Email: "op@example.com"},
			storedUnder:   preferences.PlatformOperatorTenantID,
			noTenantRoles: true,
		},
		{
			// An account of tenant t1 invited into a company of tenant t2.
			name:          "sign-in to another tenant's workspace",
			user:          &types.User{ID: "u1", Email: "user@example.com", TenantID: "t1"},
			storedUnder:   "t1",
			loginTenantID: "t2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newTestRepo(tc.user)
			repo.noTenantRoles = tc.noTenantRoles
			svc := newTestService(repo)
			seed := enrollUnder(t, repo, tc.storedUnder, tc.user.ID)
			ctx := context.Background()

			if !svc.TwoFactorEnabled(ctx, tc.user, tc.loginTenantID) {
				t.Fatal("the enrolled authenticator is not required at sign-in")
			}
			if svc.VerifyToken(ctx, tc.user, tc.loginTenantID, "000000") {
				t.Fatal("a wrong code was accepted")
			}
			code, err := totp.GenerateCode(seed, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if !svc.VerifyToken(ctx, tc.user, tc.loginTenantID, code) {
				t.Fatal("the authenticator's code was refused")
			}
			if svc.VerifyToken(ctx, tc.user, tc.loginTenantID, code) {
				t.Fatal("the same code was accepted twice")
			}
			stored, _ := repo.prefs.get(ctx, tc.storedUnder, tc.user.ID)
			if !twoFactorOn(parseSettings(stored.SecuritySettings)) ||
				svc.storedSecret(ctx, tc.user.ID, parseSettings(stored.SecuritySettings), keyTOTPSecret) != seed {
				t.Fatalf("sign-in changed the stored authenticator: %s", stored.SecuritySettings)
			}
		})
	}
}

func TestTwoFactorEnabled_FalseWithoutAuthenticator(t *testing.T) {
	user := &types.User{ID: "u1", TenantID: "t1"}
	svc := newTestService(newTestRepo(user))
	if svc.TwoFactorEnabled(context.Background(), user, "t1") {
		t.Fatal("an account without an authenticator reports one")
	}
	op := &types.User{ID: "op1"}
	repo := newTestRepo(op)
	repo.noTenantRoles = true
	if newTestService(repo).TwoFactorEnabled(context.Background(), op, "") {
		t.Fatal("a platform operator without an authenticator reports one")
	}
}

func TestMergeClientSettingsKeepsServerManagedKeys(t *testing.T) {
	svc := newTestService(newTestRepo(nil))
	user := &types.User{
		ID:               "u1",
		TenantID:         "t1",
		SecuritySettings: []byte(`{"two_factor_enabled":true,"totp_secret":"enc","totp_last_step":42,"login_alerts":true}`),
	}
	incoming := []byte(`{"two_factor_enabled":false,"totp_secret":"mine","totp_last_step":0,"login_alerts":false,"session_timeout":15}`)

	merged, err := svc.MergeClientSettings(context.Background(), user, incoming)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	got := parseSettings(merged)
	if got["two_factor_enabled"] != true || got["totp_secret"] != "enc" || got["totp_last_step"] != float64(42) {
		t.Fatalf("server-managed MFA keys changed: %v", got)
	}
	if got["login_alerts"] != false || got["session_timeout"] != float64(15) {
		t.Fatalf("client preferences not applied: %v", got)
	}
	if _, err := svc.MergeClientSettings(context.Background(), user, []byte(`"x"`)); err == nil {
		t.Fatal("expected a non-object security_settings to be rejected")
	}
}

// End to end for a platform operator: enroll while signed in (the role is on
// the context), then sign in again (no role on the context yet).
func TestPlatformOperatorEnrollmentIsRequiredAtNextSignIn(t *testing.T) {
	op := &types.User{ID: "op1", Email: "op@example.com"}
	repo := newTestRepo(op)
	repo.noTenantRoles = true
	svc := newTestService(repo)
	signedIn := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op1", Role: "platform_admin"})

	if _, err := svc.Begin(signedIn, "op1"); err != nil {
		t.Fatalf("begin: %v", err)
	}
	stored, _ := repo.prefs.get(signedIn, preferences.PlatformOperatorTenantID, "op1")
	if stored == nil {
		t.Fatal("enrollment was not stored under the platform pseudo-tenant")
	}
	pending := svc.storedSecret(signedIn, "op1", parseSettings(stored.SecuritySettings), keyTOTPPending)
	code, err := totp.GenerateCode(pending, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Confirm(signedIn, "op1", code); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	if !svc.TwoFactorEnabled(context.Background(), op, "") {
		t.Fatal("the operator's authenticator is not required at the next sign-in")
	}
}
