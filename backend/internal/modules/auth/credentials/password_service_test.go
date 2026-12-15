package credentials

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"

	"golang.org/x/crypto/bcrypt"
)

func TestSendPasswordResetEmail(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		svc := newTestService(t, Deps{Users: &fakeUsers{}})
		if err := svc.SendPasswordResetEmail(context.Background(), "", ""); err == nil {
			t.Fatal("expected validation error")
		}
	})

	t.Run("unknown user is silent success", func(t *testing.T) {
		svc := newTestService(t, Deps{Users: &fakeUsers{}})
		if err := svc.SendPasswordResetEmail(context.Background(), "missing@example.com", ""); err != nil {
			t.Fatalf("expected nil: %v", err)
		}
	})

	t.Run("stores reset token", func(t *testing.T) {
		userRepo := &fakeUsers{
			usersByEmail: map[string]*types.User{
				"user@example.com": {ID: "u1", TenantID: "t1", Email: "user@example.com"},
			},
		}
		tokens := newMemoryTokenStore()
		svc := newTestService(t, Deps{Users: userRepo, Tokens: tokens})
		for i := 0; i < 2; i++ {
			if err := svc.SendPasswordResetEmail(context.Background(), "user@example.com", ""); err != nil {
				t.Fatalf("send reset: %v", err)
			}
		}
		if n := tokens.count("u1", TokenPasswordReset); n != 1 {
			t.Fatalf("user holds %d reset tokens, want only the newest", n)
		}
	})
}

// blockingMailer holds every send until release is closed.
type blockingMailer struct {
	release chan struct{}
	sent    chan string
}

func (blockingMailer) Available() bool { return true }
func (m blockingMailer) Send(_ context.Context, to, _, _ string) error {
	<-m.release
	m.sent <- to
	return nil
}

// The forgot-password answer for a known address must not wait for the mail
// server: an unknown address returns at once, so the wait would tell them apart.
func TestSendPasswordResetEmail_DoesNotWaitForTheMailServer(t *testing.T) {
	mailer := blockingMailer{release: make(chan struct{}), sent: make(chan string, 1)}
	svc := newTestService(t, Deps{
		Users: &fakeUsers{usersByEmail: map[string]*types.User{
			"user@example.com": {ID: "u1", TenantID: "t1", Email: "user@example.com"},
		}},
		Email: platformemail.NewService(mailer),
	})

	done := make(chan error, 1)
	go func() { done <- svc.SendPasswordResetEmail(context.Background(), "user@example.com", "") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("send reset: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(mailer.release)
		t.Fatal("the request waited for the mail server")
	}

	close(mailer.release)
	if err := svc.Drain(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case to := <-mailer.sent:
		if to != "user@example.com" {
			t.Fatalf("reset mail went to %q", to)
		}
	default:
		t.Fatal("the reset mail was never sent")
	}
}

func TestResetUserPassword(t *testing.T) {
	ctx := context.Background()
	token := "reset-token-abc"
	tokens := newMemoryTokenStore()
	tokens.seed(TokenPasswordReset, "u1", "t1", token, time.Now().Add(time.Hour))

	hash, _ := bcrypt.GenerateFromPassword([]byte("old"), bcrypt.DefaultCost)
	userRepo := &fakeUsers{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", PasswordHash: string(hash), TenantID: "t1"},
		},
	}
	svc := newTestService(t, Deps{Users: userRepo, Tokens: tokens})

	if err := svc.ResetUserPassword(ctx, token, "NewPass1234!"); err != nil {
		t.Fatalf("reset password: %v", err)
	}
	updated, err := userRepo.FindByID(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(updated.PasswordHash), []byte("NewPass1234!")); err != nil {
		t.Fatal("password was not updated")
	}
	if err := svc.ResetUserPassword(ctx, token, "OtherPass1234!"); err == nil {
		t.Fatal("reset token accepted twice")
	}
}

func TestResetUserPassword_Validation(t *testing.T) {
	svc := newTestService(t, Deps{Users: &fakeUsers{}})
	if err := svc.ResetUserPassword(context.Background(), "", "NewPass1234!"); err == nil {
		t.Fatal("expected validation error")
	}
	if err := svc.ResetUserPassword(context.Background(), "tok", "weak"); err == nil {
		t.Fatal("expected weak password error")
	}
}
