package online

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestSendChecksTurnstileBeforeOpeningDB(t *testing.T) {
	svc := New(pluginkit.ServiceDeps{
		Config: config.Config{
			TurnstileSiteKey: "site-key-test",
			TurnstileSecret:  "secret-test",
		},
	}, nil)
	if svc.turnstile == nil || !svc.turnstile.Enabled() {
		t.Fatal("expected turnstile verifier to be enabled")
	}
	_, err := svc.Send(context.Background(), "valid-looking-link-token", Request{
		QuoteRequest: QuoteRequest{OrderType: "takeaway"},
		Name:         "Ali",
		Phone:        "01012345678",
		RequestID:    strings.Repeat("a", 32),
	})
	if err == nil {
		t.Fatal("expected missing turnstile token to fail")
	}
	if !errors.Is(err, captcha.ErrRequired()) && !strings.Contains(err.Error(), "captcha") {
		t.Fatalf("expected captcha error, got %v", err)
	}
}
