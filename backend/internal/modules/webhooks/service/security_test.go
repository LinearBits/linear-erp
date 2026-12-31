package service

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

var testAppKey = bytes.Repeat([]byte{0x22}, 32)

func TestSecretCrypto_RoundTrip(t *testing.T) {
	c := newSecretCrypto(testAppKey)

	const plain = "super-secret-hmac-key"
	enc, err := c.encrypt(plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if enc == plain {
		t.Fatal("ciphertext must differ from plaintext")
	}
	if !strings.HasPrefix(enc, secretCipherPrefix) {
		t.Fatalf("ciphertext missing prefix: %q", enc)
	}
	if strings.Contains(enc, plain) {
		t.Fatal("plaintext leaked into ciphertext")
	}

	got, err := c.decrypt(enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != plain {
		t.Fatalf("round-trip mismatch: got %q want %q", got, plain)
	}

	// Two encryptions of the same plaintext must differ (random IV).
	enc2, _ := c.encrypt(plain)
	if enc == enc2 {
		t.Fatal("expected distinct ciphertexts for repeated encryption")
	}
}

// Tampered ciphertext must fail closed on decrypt.
func TestSecretCrypto_RejectsTamperedCiphertext(t *testing.T) {
	c := newSecretCrypto(testAppKey)
	enc, err := c.encrypt("hook-secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	// Flip the final ciphertext character to a guaranteed-different value.
	// Appending a fixed literal ("XX") matched the real trailing characters
	// about 1 in 4096 runs, leaving the string untampered and the test flaky.
	replacement := byte('A')
	if enc[len(enc)-1] == 'A' {
		replacement = 'B'
	}
	tampered := enc[:len(enc)-1] + string(replacement)
	if _, err := c.decrypt(tampered); err == nil {
		t.Fatal("expected decrypt failure for tampered webhook secret ciphertext")
	}
}

func TestRedactSecretMaterial(t *testing.T) {
	in := "delivery failed for " + secretCipherPrefix + "AAAABBBBCCCCdddd== retrying"
	out := redactSecretMaterial(in)
	if strings.Contains(out, secretCipherPrefix) {
		t.Fatalf("cipher token not redacted: %q", out)
	}
	if !strings.Contains(out, "[redacted-secret]") {
		t.Fatalf("missing redaction marker: %q", out)
	}
}

// Service-level encryption at rest for webhook registration.
func TestDefaultWebhookService_EncryptsSecretAtRest(t *testing.T) {
	svc := &DefaultWebhookService{
		crypto: newSecretCrypto(testAppKey),
	}
	const raw = "hook-hmac-secret"
	stored, err := svc.encryptWebhookSecretForStorage(raw)
	if err != nil {
		t.Fatalf("encryptWebhookSecretForStorage: %v", err)
	}
	if stored == raw {
		t.Fatal("stored secret must be encrypted, not plaintext")
	}
	if !strings.HasPrefix(stored, secretCipherPrefix) {
		t.Fatalf("stored secret missing cipher prefix: %q", stored)
	}
	got, err := svc.resolveHookSecret(stored)
	if err != nil || got != raw {
		t.Fatalf("resolveHookSecret round-trip failed: %q %v", got, err)
	}
}

func TestIsPrivateIP(t *testing.T) {
	cases := []struct {
		ip      string
		private bool
	}{
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"127.0.0.1", true},
		{"10.0.0.5", true},
		{"192.168.1.1", true},
		{"172.16.0.1", true},
		{"169.254.169.254", true}, // cloud metadata (IPv4)
		{"169.254.0.1", true},     // link-local
		{"0.0.0.0", true},         // unspecified
		{"::1", true},             // IPv6 loopback
		{"fe80::1", true},         // IPv6 link-local
		{"fc00::1", true},         // IPv6 ULA (IsPrivate)
		{"fd00:ec2::254", true},   // AWS IPv6 metadata
		{"2606:4700:4700::1111", false},
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("bad test IP %q", c.ip)
		}
		if got := safehttp.IsBlockedIP(ip); got != c.private {
			t.Errorf("isPrivateIP(%s) = %v, want %v", c.ip, got, c.private)
		}
	}
	if !safehttp.IsBlockedIP(nil) {
		t.Error("isPrivateIP(nil) should fail closed (true)")
	}
}

func TestBreakerOutcome(t *testing.T) {
	if resilience.EndpointError(nil, 200) != nil {
		t.Error("2xx must be success")
	}
	if resilience.EndpointError(nil, 404) != nil {
		t.Error("4xx must NOT trip breaker")
	}
	if resilience.EndpointError(nil, 500) == nil {
		t.Error("5xx must count as failure")
	}
	if resilience.EndpointError(context.DeadlineExceeded, 0) == nil {
		t.Error("transport error must count as failure")
	}
}

func TestPrepareWebhookWrite_RejectsCipherPrefix(t *testing.T) {
	svc := &DefaultWebhookService{crypto: newSecretCrypto(testAppKey)}
	enc, err := svc.encryptWebhookSecretForStorage("a-valid-webhook-secret-123")
	if err != nil {
		t.Fatal(err)
	}
	err = svc.prepareWebhookWrite(context.Background(), map[string]any{
		"url":    "https://8.8.8.8/hook",
		"events": []string{"sale.created"},
		"secret": enc,
	}, true)
	if err == nil {
		t.Fatal("expected prepareWebhookWrite to reject client-supplied ciphertext prefix")
	}
}

func TestSecretCrypto_TenantAADWithLegacyFallback(t *testing.T) {
	c := newSecretCrypto(testAppKey)
	const plain = "hook-secret-aad"
	legacy, err := c.encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.decryptForTenant("tenant-a", legacy); err != nil || got != plain {
		t.Fatalf("legacy decrypt fallback failed: %q %v", got, err)
	}
	bound, err := c.encryptForTenant("tenant-a", plain)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.decryptForTenant("tenant-a", bound); err != nil || got != plain {
		t.Fatalf("tenant-bound decrypt failed: %q %v", got, err)
	}
	if _, err := c.decryptForTenant("tenant-b", bound); err == nil {
		t.Fatal("expected decrypt with wrong tenant AAD to fail")
	}
}
