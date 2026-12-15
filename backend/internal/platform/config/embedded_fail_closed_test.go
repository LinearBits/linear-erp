package config

import (
	"strings"
	"testing"
)

func TestLoadEmbedded_RequiresAppEnv(t *testing.T) {
	t.Setenv("SECRETS_YAML_PATH", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("APP_ENCRYPTION_KEY", strings.Repeat("ab", 32))
	_, err := LoadEmbedded(EmbeddedOptions{DatabaseURL: "postgres://u:p@localhost:5432/erp_test"})
	if err == nil || !strings.Contains(err.Error(), "APP_ENV is required") {
		t.Fatalf("got %v, want APP_ENV is required", err)
	}
}

// Development used to derive the key from sha256(DATABASE_URL): anyone who
// knew the URL could unseal every secret, and a new URL orphaned them all.
func TestLoadEmbedded_RequiresEncryptionKeyInDevelopment(t *testing.T) {
	t.Setenv("SECRETS_YAML_PATH", "")
	t.Setenv("APP_ENCRYPTION_KEY", "")
	_, err := LoadEmbedded(EmbeddedOptions{AppEnv: "development", DatabaseURL: "postgres://u:p@localhost:5432/erp_test"})
	if err == nil || !strings.Contains(err.Error(), "APP_ENCRYPTION_KEY is required in development") {
		t.Fatalf("got %v, want APP_ENCRYPTION_KEY is required in development", err)
	}
}
