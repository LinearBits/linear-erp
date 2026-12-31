package mfa

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"

	"github.com/pquerna/otp/totp"
)

func TestVerifyUserMFAToken_WithTOTPSecret(t *testing.T) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "LinearBits", AccountName: "test@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	validCode, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	user := &types.User{
		ID: "u1",
		SecuritySettings: mustJSON(map[string]any{
			"two_factor_enabled": true,
			"totp_secret":        sealTestSecret("u1", key.Secret()),
		}),
	}
	svc := newTestService(newTestRepo(nil))
	if !svc.VerifyToken(context.Background(), user, "t1", validCode) {
		t.Fatal("expected valid TOTP code")
	}
	if svc.VerifyToken(context.Background(), user, "t1", "000000") {
		t.Fatal("expected invalid TOTP code to fail")
	}
}

type sourceTenantRepo struct {
	*mfaTestUserRepo
	prefsByTenant map[string]*types.UserPreferences
	mergedTenant  string
}

func (r *sourceTenantRepo) GetUserPreferences(_ context.Context, tenantID, _ string) (*types.UserPreferences, error) {
	return r.prefsByTenant[tenantID], nil
}

func (r *sourceTenantRepo) MergeUserPreferences(_ context.Context, tenantID, _ string, patch types.UserPreferencesPatch) (*types.UserPreferences, error) {
	r.mergedTenant = tenantID
	if patch.SecuritySettings != nil {
		return &types.UserPreferences{SecuritySettings: *patch.SecuritySettings}, nil
	}
	return &types.UserPreferences{}, nil
}

func TestVerifyToken_PersistsLastStepToSourceTenant(t *testing.T) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "LinearBits", AccountName: "test@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	base := newTestRepo(nil)
	repo := &sourceTenantRepo{
		mfaTestUserRepo: base,
		prefsByTenant: map[string]*types.UserPreferences{
			"tenant-origin": {
				SecuritySettings: mustJSON(map[string]any{
					"two_factor_enabled": true,
					"totp_secret":        sealTestSecret("u1", key.Secret()),
				}),
			},
		},
	}
	user := &types.User{ID: "u1", TenantID: "tenant-home"}
	svc := NewService(Deps{
		Users:       repo,
		Preferences: preferences.NewService(repo),
		Secrets:     testSecrets,
		RateLimiter: allowLimiter{},
		Steps:       &fakeTOTPLedger{used: map[string]bool{}},
		Audit:       platformaudit.NullWriter{},
	})
	if !svc.VerifyToken(context.Background(), user, "tenant-origin", code) {
		t.Fatal("expected valid TOTP code from source tenant preferences")
	}
	if repo.mergedTenant != "tenant-origin" {
		t.Fatalf("mergedTenant = %q, want tenant-origin", repo.mergedTenant)
	}
}
