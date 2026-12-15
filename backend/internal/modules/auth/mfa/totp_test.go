package mfa

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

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
