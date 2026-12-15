package config

import (
	"testing"
)

func setMinimalValidEnv(t *testing.T) {
	t.Helper()
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret-with-enough-length-for-validation-checks")
	t.Setenv("DATABASE_URL", "postgres://localhost/test?sslmode=require")
	t.Setenv("HTTP_PORT", "8080")
	t.Setenv("JWT_EXPIRY_HOURS", "24")
	t.Setenv("DB_SLOW_QUERY_MS", "100")
	t.Setenv("DB_SLOW_QUERY_WARN_MS", "400")
	t.Setenv("DB_QUERY_LOG_SAMPLE_EVERY", "1")
	t.Setenv("TRACK_SESSION_MIN_UPDATE_SEC", "15")
}

func TestValidate_RejectsAuthDisableMFAInProductionLikeEnvironments(t *testing.T) {
	for _, appEnv := range []string{"production", "staging"} {
		t.Run(appEnv, func(t *testing.T) {
			setMinimalValidEnv(t)
			setProductionLikeTestEnv(t)
			t.Setenv("APP_ENV", appEnv)
			t.Setenv("SENTRY_DSN", "https://example@sentry.io/1")
			t.Setenv("OTLP_ENDPOINT", "localhost:4317")
			t.Setenv("CORS_ORIGINS", "https://app.example.com")
			t.Setenv("JWT_SECRET", "48337d52-1d21-528a-9e16-b80a9df9b531")

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}

			t.Setenv("AUTH_DISABLE_MFA", "1")
			if err := cfg.validate(); err == nil {
				t.Fatalf("expected AUTH_DISABLE_MFA to be rejected in %s", appEnv)
			} else if err.Error() != "AUTH_DISABLE_MFA cannot be enabled in production or staging" {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidate_AllowsAuthDisableMFAInDevelopment(t *testing.T) {
	setMinimalValidEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("AUTH_DISABLE_MFA", "1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if err := cfg.validate(); err != nil {
		t.Fatalf("expected dev config to validate with AUTH_DISABLE_MFA, got %v", err)
	}
}
