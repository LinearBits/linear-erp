package mfa

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// enrolled returns a service whose user u1 has an active authenticator, the
// authenticator's seed and the recovery codes issued with it.
func enrolled(t *testing.T) (*Service, *types.User, context.Context, string, []string) {
	t.Helper()
	user := &types.User{ID: "u1", Email: "user@example.com", TenantID: "t1"}
	svc := newTestService(newTestRepo(user))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
	if _, err := svc.Begin(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.loadSettings(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	seed := svc.storedSecret(ctx, user.ID, loaded, keyTOTPPending)
	code, _ := totp.GenerateCode(seed, time.Now())
	status, err := svc.Confirm(ctx, "u1", code)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.RecoveryCodes) != recoveryCodeCount || status.RecoveryCodesRemaining != recoveryCodeCount {
		t.Fatalf("activation must hand out %d recovery codes: %+v", recoveryCodeCount, status)
	}
	return svc, user, ctx, seed, status.RecoveryCodes
}

func TestRecoveryCodes_SignInOnceEach(t *testing.T) {
	svc, user, ctx, _, codes := enrolled(t)
	for _, c := range codes {
		if !IsRecoveryCode(c) {
			t.Fatalf("issued code %q does not read as a recovery code", c)
		}
	}
	// Stored as hashes only.
	loaded, _ := svc.loadSettings(ctx, user)
	for _, h := range storedRecoveryHashes(loaded) {
		for _, c := range codes {
			if h == c || h == NormalizeRecoveryCode(c) {
				t.Fatal("a recovery code is stored in plain text")
			}
		}
	}

	typed := " " + codes[3] + " " // as pasted, case and spacing aside
	if !svc.VerifyToken(ctx, user, "t1", typed) {
		t.Fatal("a recovery code must sign in")
	}
	if svc.VerifyToken(ctx, user, "t1", codes[3]) {
		t.Fatal("a recovery code must work once only")
	}
	if svc.VerifyToken(ctx, user, "t1", "zzzzz-zzzzz") {
		t.Fatal("an unknown recovery code must be refused")
	}
	status, err := svc.Status(ctx, "u1")
	if err != nil || status.RecoveryCodesRemaining != recoveryCodeCount-1 {
		t.Fatalf("remaining = %+v err=%v, want %d", status, err, recoveryCodeCount-1)
	}
}

func TestRecoveryCodes_TurnOffLostAuthenticatorAndRegenerate(t *testing.T) {
	svc, _, ctx, seed, codes := enrolled(t)

	// Regenerate with a current authenticator code: the old set stops working.
	code, _ := totp.GenerateCode(seed, time.Now().Add(totpPeriodSeconds*time.Second))
	fresh, err := svc.RegenerateRecoveryCodes(ctx, "u1", code)
	if err != nil || len(fresh.RecoveryCodes) != recoveryCodeCount {
		t.Fatalf("regenerate: %+v %v", fresh, err)
	}
	if _, err := svc.Disable(ctx, "u1", codes[0]); err == nil {
		t.Fatal("a code from the replaced set must not turn the authenticator off")
	}
	status, err := svc.Disable(ctx, "u1", fresh.RecoveryCodes[0])
	if err != nil || status.Enrolled {
		t.Fatalf("a recovery code must turn off a lost authenticator: %+v %v", status, err)
	}
	if status, _ := svc.Status(ctx, "u1"); status.Enrolled || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("after disable: %+v", status)
	}
}

// An active authenticator cannot be swapped by starting a new enrollment:
// that needs it turned off first, with a code from it.
func TestBegin_RefusesWhileAnAuthenticatorIsActive(t *testing.T) {
	svc, _, ctx, _, _ := enrolled(t)
	if _, err := svc.Begin(ctx, "u1"); !apperr.IsConflict(err) {
		t.Fatalf("Begin with MFA on: err = %v, want conflict", err)
	}
}

func TestReset_DropsAuthenticatorAndRecoveryCodes(t *testing.T) {
	svc, user, ctx, _, codes := enrolled(t)
	if err := svc.Reset(ctx, user); err != nil {
		t.Fatal(err)
	}
	if svc.TwoFactorEnabled(ctx, user, "t1") {
		t.Fatal("reset must turn the authenticator off")
	}
	if svc.VerifyToken(ctx, user, "t1", codes[1]) {
		t.Fatal("reset must drop the recovery codes")
	}
}

func TestIsRecoveryCode(t *testing.T) {
	for code, want := range map[string]bool{
		"abcde-fghjk": true,
		"ABCDE FGHJK": true,
		"123456":      false,
		"abcde-fghj0": false, // 0 is not in the alphabet
		"abcde":       false,
	} {
		if got := IsRecoveryCode(code); got != want {
			t.Errorf("IsRecoveryCode(%q) = %v, want %v", code, got, want)
		}
	}
}
