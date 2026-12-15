package credentials

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

func TestResendVerificationEmail_UnverifiedUser(t *testing.T) {
	unverified := false
	userRepo := &fakeUsers{
		usersByEmail: map[string]*types.User{
			"pending@example.com": {
				ID: "u-pending", Email: "pending@example.com", TenantID: "t1", IsVerified: &unverified,
			},
		},
		usersByID: map[string]*types.User{
			"u-pending": {
				ID: "u-pending", Email: "pending@example.com", TenantID: "t1", IsVerified: &unverified,
			},
		},
	}
	tokens := newMemoryTokenStore()
	svc := newTestService(t, Deps{Users: userRepo, Tokens: tokens, Email: testMailer()})
	if err := svc.ResendVerificationEmail(context.Background(), "pending@example.com", ""); err != nil {
		t.Fatalf("resend: %v", err)
	}
	if n := tokens.count("u-pending", TokenEmailVerify); n != 1 {
		t.Fatalf("stored %d verification tokens, want 1", n)
	}
}

func TestResendVerificationEmail_AlreadyVerifiedNoOp(t *testing.T) {
	verified := true
	userRepo := &fakeUsers{
		usersByEmail: map[string]*types.User{
			"ok@example.com": {ID: "u1", Email: "ok@example.com", IsVerified: &verified},
		},
	}
	svc := newTestService(t, Deps{Users: userRepo})
	if err := svc.ResendVerificationEmail(context.Background(), "ok@example.com", ""); err != nil {
		t.Fatalf("expected silent success: %v", err)
	}
}
