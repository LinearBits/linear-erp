package config

import (
	"strings"
	"testing"
)

func TestEmbeddedProductionUsesHostAuthAndBackup(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("JWT_SECRET", strings.Repeat("x", 64))
	t.Setenv("CORS_ORIGINS", "https://linearbits.com")
	for _, key := range []string{"TURNSTILE_SITE_KEY", "TURNSTILE_SECRET", "BACKUP_S3_BUCKET", "BACKUP_S3_REGION", "BACKUP_S3_ACCESS_KEY_ID", "BACKUP_S3_SECRET_ACCESS_KEY", "WEBHOOK_ALLOWED_HOSTS"} {
		t.Setenv(key, "")
	}
	opts := EmbeddedOptions{
		AppEnv:         "production",
		DatabaseURL:    "postgres://runtime:secure@database:5432/app?sslmode=require",
		AllowedOrigins: []string{"https://linearbits.com"},
	}
	if _, err := LoadEmbedded(opts); err != nil {
		t.Fatalf("embedded production config: %v", err)
	}
	t.Setenv("METRICS_BEARER_TOKEN", "")
	if _, err := LoadEmbedded(opts); err == nil || !strings.Contains(err.Error(), "METRICS_BEARER_TOKEN") {
		t.Fatalf("mounted operator endpoints must require a bearer token: %v", err)
	}
}
