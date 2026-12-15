package service

import (
	"os"
	"strings"
	"testing"
)

func TestValidateWebhookURLProductionWithoutAllowlistFailsClosed(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("WEBHOOK_ALLOWED_HOSTS", "")
	if _, err := ValidateWebhookURL("https://example.com/hook"); err == nil || !strings.Contains(err.Error(), "WEBHOOK_ALLOWED_HOSTS") {
		t.Fatalf("missing production allowlist must reject delivery: %v", err)
	}
}

func TestValidateWebhookURL_rejectsPrivate(t *testing.T) {
	t.Parallel()
	for _, u := range []string{
		"http://127.0.0.1/hook",
		"http://10.0.0.1/hook",
		"http://192.168.1.1/hook",
		"http://172.16.0.1/hook",
		"http://[::1]/hook",
		"http://224.0.0.1/hook",
		"http://255.255.255.255/hook",
		"http://[ff02::1]/hook",
		"http://100.64.0.1/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://[::ffff:127.0.0.1]/hook",
		"http://[fd00::1]/hook",
		"http://[64:ff9b::a00:1]/hook",
		"http://240.0.0.1/hook",
		"http://198.18.0.1/hook",
		"http://[2002:7f00:1::]/hook",
		"ftp://example.com/hook",
	} {
		if _, err := ValidateWebhookURL(u); err == nil {
			t.Fatalf("expected error for %q", u)
		}
	}
}

func TestValidateWebhookURL_allowsPublicHTTPS(t *testing.T) {
	t.Parallel()
	// example.com is reserved and reliably resolves (IANA); avoid soft-DNS hosts.
	if _, err := ValidateWebhookURL("https://example.com/path"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateWebhookURL_rejectsUnresolvableHost(t *testing.T) {
	t.Parallel()
	// .invalid is reserved (RFC 6761) and must not resolve.
	if _, err := ValidateWebhookURL("https://linearbits-webhook-test.invalid/hook"); err == nil {
		t.Fatal("expected DNS resolution failure to reject URL at registration")
	}
}

func TestValidateWebhookURL_allowlist(t *testing.T) {
	t.Setenv("WEBHOOK_ALLOWED_HOSTS", "example.com")
	if _, err := ValidateWebhookURL("https://example.com/a"); err != nil {
		t.Fatalf("expected allowlisted host: %v", err)
	}
	if _, err := ValidateWebhookURL("https://other.example.com/a"); err == nil {
		t.Fatal("expected allowlist rejection")
	}
	os.Unsetenv("WEBHOOK_ALLOWED_HOSTS")
}
