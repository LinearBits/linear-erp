package config

import (
	"testing"
)

func TestResolveListenPortPrefersHTTPPortOverRailwayPORT(t *testing.T) {
	clearEnv(t)
	t.Setenv("PORT", "3333")
	t.Setenv("HTTP_PORT", "8080")

	if got := ResolveListenPort(); got != "8080" {
		t.Fatalf("expected HTTP_PORT to win over PORT, got %q", got)
	}
}

func TestResolveListenPortUsesHTTPPortWhenPortUnset(t *testing.T) {
	clearEnv(t)
	t.Setenv("HTTP_PORT", "9090")

	if got := ResolveListenPort(); got != "9090" {
		t.Fatalf("got %q, want 9090", got)
	}
}

func TestResolveListenPortDefaults8081(t *testing.T) {
	clearEnv(t)

	if got := ResolveListenPort(); got != "8081" {
		t.Fatalf("got %q, want 8081", got)
	}
}

func TestStagingConfigLoadsUnderStrictRules(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "staging")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://staging.web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.AppEnv.IsProductionLike() {
		t.Fatal("expected IsProductionLike for staging")
	}
	if cfg.AppEnv.IsProduction() {
		t.Fatal("staging must not report IsProduction()")
	}
}
