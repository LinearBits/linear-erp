package seed

import (
	"testing"
)

func TestResolvePlatformOperatorCredentials_Empty(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "")
	t.Setenv("PLATFORM_PASSWORD", "")
	creds, err := ResolvePlatformOperatorCredentials()
	if err != nil {
		t.Fatalf("empty env should be a no-op: %v", err)
	}
	if creds.Email != "" || creds.Password != "" {
		t.Fatalf("expected empty credentials, got %+v", creds)
	}
}

func TestResolvePlatformOperatorCredentials_Partial(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "platform-admin@linearbits.com")
	t.Setenv("PLATFORM_PASSWORD", "")
	if _, err := ResolvePlatformOperatorCredentials(); err == nil {
		t.Fatal("expected error when only username is set")
	}

	t.Setenv("PLATFORM_USERNAME", "")
	t.Setenv("PLATFORM_PASSWORD", "Linearbits@2026Admin!")
	if _, err := ResolvePlatformOperatorCredentials(); err == nil {
		t.Fatal("expected error when only password is set")
	}
}

func TestResolvePlatformOperatorCredentials_Valid(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "  Platform-Admin@Linearbits.com ")
	t.Setenv("PLATFORM_PASSWORD", "Linearbits@2026Admin!")
	creds, err := ResolvePlatformOperatorCredentials()
	if err != nil {
		t.Fatalf("expected valid credentials: %v", err)
	}
	if creds.Email != "platform-admin@linearbits.com" {
		t.Fatalf("email = %q", creds.Email)
	}
	if creds.Password != "Linearbits@2026Admin!" {
		t.Fatal("password mismatch")
	}
}

func TestResolvePlatformOperatorCredentials_InvalidEmail(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "not-an-email")
	t.Setenv("PLATFORM_PASSWORD", "Linearbits@2026Admin!")
	if _, err := ResolvePlatformOperatorCredentials(); err == nil {
		t.Fatal("expected invalid email error")
	}
}

func TestResolvePlatformOperatorCredentials_WeakPassword(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "platform-admin@linearbits.com")
	t.Setenv("PLATFORM_PASSWORD", "short")
	if _, err := ResolvePlatformOperatorCredentials(); err == nil {
		t.Fatal("expected weak password error")
	}
}

func TestApplyPlatformOperatorEnvToRecords(t *testing.T) {
	t.Setenv("PLATFORM_USERNAME", "ops@linearbits.com")
	t.Setenv("PLATFORM_PASSWORD", "Linearbits@2026Admin!")
	raw := []map[string]any{
		{"seed_role": "platform_bootstrap", "email": "old@linearbits.com", "password": ""},
		{"seed_role": "tenant_demo", "email": "demo@linearbits.com", "password": "keep"},
	}
	if err := applyPlatformOperatorEnvToRecords(raw); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if raw[0]["email"] != "ops@linearbits.com" || raw[0]["password"] != "Linearbits@2026Admin!" {
		t.Fatalf("platform row not overlaid: %+v", raw[0])
	}
	if raw[1]["email"] != "demo@linearbits.com" || raw[1]["password"] != "keep" {
		t.Fatalf("tenant_demo row should stay unchanged: %+v", raw[1])
	}
}
