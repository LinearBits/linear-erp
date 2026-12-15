//go:build resend_live

package email

import (
	"context"
	"os"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

// TestResendLiveSend sends a real email when RESEND_LIVE=1 (manual verification).
func TestResendLiveSend(t *testing.T) {
	if os.Getenv("RESEND_LIVE") != "1" {
		t.Skip("set RESEND_LIVE=1 to run")
	}
	cfg, err := platformcfg.Load()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewDeliverer(Config{
		ResendAPIKey: cfg.ResendAPIKey,
		From:         cfg.SMTPFrom,
	}))
	if !svc.Available() {
		t.Fatalf("email not configured (resend=%v from=%q)", cfg.ResendAPIKey != "", cfg.SMTPFrom)
	}
	to := os.Getenv("RESEND_LIVE_TO")
	if to == "" {
		t.Fatal("set RESEND_LIVE_TO to the address that should receive the live email")
	}
	if err := svc.SendPasswordReset(context.Background(), to, PasswordResetData{
		ResetURL:  cfg.AppBaseURL + "/reset-password?token=live-test",
		UserName:  "Live Test",
		ExpiresIn: "1 hour",
	}); err != nil {
		t.Fatal(err)
	}
}
