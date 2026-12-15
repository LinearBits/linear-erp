package credentials

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestSendEmailVerification(t *testing.T) {
	userRepo := &fakeUsers{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", Email: "user@example.com", TenantID: "t1"},
		},
	}
	tokens := newMemoryTokenStore()
	svc := newTestService(t, Deps{Users: userRepo, Tokens: tokens, Email: testMailer()})
	if err := svc.SendEmailVerification(context.Background(), ""); err == nil {
		t.Fatal("expected validation error")
	}
	if err := svc.SendEmailVerification(context.Background(), "u1"); err != nil {
		t.Fatalf("send verification: %v", err)
	}
	updated, _ := userRepo.FindByID(context.Background(), "u1")
	if updated.IsVerified == nil || *updated.IsVerified {
		t.Fatalf("expected unverified flag, got %v", updated.IsVerified)
	}
	if n := tokens.count("u1", TokenEmailVerify); n != 1 {
		t.Fatalf("stored %d verification tokens, want 1", n)
	}
}

func TestResendVerificationEmail_SilentForUnknown(t *testing.T) {
	svc := newTestService(t, Deps{Users: &fakeUsers{}})
	if err := svc.ResendVerificationEmail(context.Background(), "missing@example.com", ""); err != nil {
		t.Fatalf("expected nil: %v", err)
	}
}

func TestVerifyEmail_Success(t *testing.T) {
	ctx := context.Background()
	token := "verify-token"
	tokens := newMemoryTokenStore()
	tokens.seed(TokenEmailVerify, "u1", "t1", token, time.Now().Add(time.Hour))
	verified := false
	userRepo := &fakeUsers{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", TenantID: "t1", Email: "user@example.com", IsVerified: &verified},
		},
	}
	svc := newTestService(t, Deps{Users: userRepo, Tokens: tokens, Email: testMailer()})
	if email, err := svc.VerifyEmail(ctx, token); err != nil || email == "" {
		t.Fatalf("verify: %v", err)
	}
	if _, err := svc.VerifyEmail(ctx, token); err == nil {
		t.Fatal("verification token accepted twice")
	}
	updated, _ := userRepo.FindByID(ctx, "u1")
	if updated.IsVerified == nil || !*updated.IsVerified {
		t.Fatal("expected verified user")
	}
}

func TestVerifyEmail_ExpiredToken(t *testing.T) {
	ctx := context.Background()
	token := "expired-token"
	tokens := newMemoryTokenStore()
	tokens.seed(TokenEmailVerify, "u1", "t1", token, time.Now().Add(-time.Hour))
	svc := newTestService(t, Deps{Users: &fakeUsers{}, Tokens: tokens, Email: testMailer()})
	if _, err := svc.VerifyEmail(ctx, token); err == nil {
		t.Fatal("expected expired token error")
	}
}

func TestSendEmailVerification_RequiresEmailDelivery(t *testing.T) {
	userRepo := &fakeUsers{usersByID: map[string]*types.User{"u1": {ID: "u1", Email: "user@example.com"}}}
	svc := newTestService(t, Deps{Users: userRepo, Tokens: newMemoryTokenStore()})
	if err := svc.SendEmailVerification(context.Background(), "u1"); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("want 503 without email delivery, got %v", err)
	}
}
