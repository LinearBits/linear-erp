package config

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testJWTPrivateKeyPEM, testJWTPublicKeyPEM = mustGenerateTestJWTKeyPair()

func mustGenerateTestJWTKeyPair() (string, string) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		panic(err)
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	return string(privatePEM), string(publicPEM)
}

const testEncryptionKeyHex = "0101010101010101010101010101010101010101010101010101010101010101"

// clearEnv empties the process environment for a Load test and sets the two
// required values for a development run: APP_ENV and a local DATABASE_URL.
func clearEnv(t *testing.T) {
	t.Helper()
	os.Clearenv()
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_ENCRYPTION_KEY", testEncryptionKeyHex)
	t.Setenv("DATABASE_URL", "postgres://dev:dev@localhost:5432/dev?sslmode=disable")
}

func setProductionLikeTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_PRIVATE_KEY", testJWTPrivateKeyPEM)
	t.Setenv("JWT_PUBLIC_KEY", testJWTPublicKeyPEM)
	t.Setenv("REDIS_URL", "redis://secure-redis:6379")
	t.Setenv("STORAGE_PROVIDER", "s3")
	t.Setenv("S3_BUCKET", "erp-uploads")
	t.Setenv("S3_REGION", "eu-central-1")
	t.Setenv("S3_ACCESS_KEY_ID", "test-access-key")
	t.Setenv("S3_SECRET_ACCESS_KEY", "test-secret-access-key")
	t.Setenv("BACKUP_S3_BUCKET", "erp-backups")
	t.Setenv("BACKUP_S3_REGION", "eu-central-1")
	t.Setenv("BACKUP_S3_ACCESS_KEY_ID", "backup-access-key")
	t.Setenv("BACKUP_S3_SECRET_ACCESS_KEY", "backup-secret-access-key")
	t.Setenv("HTTP_PORT", "8080")
	t.Setenv("JWT_EXPIRY_HOURS", "24")
	t.Setenv("DB_SLOW_QUERY_MS", "100")
	t.Setenv("DB_SLOW_QUERY_WARN_MS", "400")
	t.Setenv("DB_QUERY_LOG_SAMPLE_EVERY", "1")
	t.Setenv("TRACK_SESSION_MIN_UPDATE_SEC", "15")
	t.Setenv("TURNSTILE_SITE_KEY", "turnstile-site")
	t.Setenv("TURNSTILE_SECRET", "turnstile-secret")
	t.Setenv("METRICS_BEARER_TOKEN", "metrics-bearer")
	t.Setenv("WEBHOOK_ALLOWED_HOSTS", "hooks.example.com")
}

func TestLoadUsesPORTWhenSet(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("PORT", "7654")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPPort != "7654" {
		t.Fatalf("HTTPPort=%q, want 7654 (PORT should win)", cfg.HTTPPort)
	}
}

func TestLoadDefaultConfig(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.HTTPPort != "8081" {
		t.Errorf("expected default HTTPPort 8081, got %s", cfg.HTTPPort)
	}
	foundFrontendOrigin := false
	for _, origin := range cfg.CORSOrigins {
		if origin == "http://localhost:5174" {
			foundFrontendOrigin = true
			break
		}
	}
	if !foundFrontendOrigin {
		t.Errorf("expected default frontend origin http://localhost:5174, got %v", cfg.CORSOrigins)
	}
	if cfg.AppName != "linear-erp-backend" {
		t.Errorf("expected default AppName linear-erp-backend, got %s", cfg.AppName)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("expected default LogLevel info, got %s", cfg.LogLevel)
	}
	if !cfg.SentryEnableLogs || cfg.SentryLogLevel != "warn" {
		t.Errorf("expected Sentry logs enabled at warn by default, got enabled=%t level=%q", cfg.SentryEnableLogs, cfg.SentryLogLevel)
	}
	if cfg.SentryErrorSampleRate != 1 || cfg.SentryTracesSampleRate != 0.1 {
		t.Errorf("unexpected Sentry sampling defaults: errors=%v traces=%v", cfg.SentryErrorSampleRate, cfg.SentryTracesSampleRate)
	}
	if cfg.DBMaxConns != 50 {
		t.Errorf("expected default DBMaxConns 50, got %d", cfg.DBMaxConns)
	}
	if cfg.DBSlowQueryMs != 100 {
		t.Errorf("expected default DBSlowQueryMs 100, got %d", cfg.DBSlowQueryMs)
	}
	if cfg.DBSlowQueryWarnMs != 400 {
		t.Errorf("expected default DBSlowQueryWarnMs 400, got %d", cfg.DBSlowQueryWarnMs)
	}
	if cfg.DBQueryLogSampleEvery != 20 {
		t.Errorf("expected default DBQueryLogSampleEvery 20, got %d", cfg.DBQueryLogSampleEvery)
	}
	if cfg.TrackSessionMinUpdateSec != 20 {
		t.Errorf("expected default TrackSessionMinUpdateSec 20, got %d", cfg.TrackSessionMinUpdateSec)
	}
	if cfg.RateLimitPerMin != 1200 {
		t.Errorf("expected configured RateLimitPerMin 1200 without RELAX_DEV_RATE_LIMITS, got %d", cfg.RateLimitPerMin)
	}
	if cfg.LoginRateLimit != 10 {
		t.Errorf(
			"expected configured LoginRateLimit 10 without RELAX_DEV_RATE_LIMITS, got %d",
			cfg.LoginRateLimit,
		)
	}
}

func TestDevelopmentRateLimitsFloorForHeadlessSuites(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("RELAX_DEV_RATE_LIMITS", "1")
	t.Setenv("RATE_LIMIT_PER_MIN", "100")
	t.Setenv("LOGIN_RATE_LIMIT_PER_MIN", "10")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.RateLimitPerMin != 100000 {
		t.Errorf("expected development floor RateLimitPerMin 100000, got %d", cfg.RateLimitPerMin)
	}
	if cfg.LoginRateLimit != 120 {
		t.Errorf("expected development floor LoginRateLimit 120, got %d", cfg.LoginRateLimit)
	}
}

func TestProductionRateLimitsRespectExplicitEnv(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://secure-user:secure-pass@secure-db:5432/secure-db?sslmode=require")
	t.Setenv("REDIS_URL", "redis://secure-redis:6379")
	t.Setenv("CORS_ORIGINS", "https://app-dev.linearbits.com")
	t.Setenv("RATE_LIMIT_PER_MIN", "100")
	t.Setenv("LOGIN_RATE_LIMIT_PER_MIN", "10")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.RateLimitPerMin != 100 {
		t.Errorf("expected RateLimitPerMin 100 from env, got %d", cfg.RateLimitPerMin)
	}
	if cfg.LoginRateLimit != 10 {
		t.Errorf("expected LoginRateLimit 10 from env, got %d", cfg.LoginRateLimit)
	}
}

func TestResolveDatabaseURLPublic(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_CONNECTION", "public")
	t.Setenv("DATABASE_PUBLIC_URL", "postgres://u:p@proxy.example.com:12345/railway")
	t.Setenv("DATABASE_URL", "postgres://u:p@private.internal:5432/railway")

	u, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "postgres://u:p@proxy.example.com:12345/railway"; u != want {
		t.Fatalf("got %q, want %q", u, want)
	}
}

func TestResolveDatabaseURLProduction(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_CONNECTION", "prod")
	t.Setenv("DATABASE_URL_PRODUCTION", "postgres://prod-db/railway")
	t.Setenv("DATABASE_URL", "postgres://dev-db/railway")

	u, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "postgres://prod-db/railway"; u != want {
		t.Fatalf("got %q, want %q", u, want)
	}
}

func TestResolveDatabaseURLProductionRequiresExplicitDSN(t *testing.T) {
	os.Clearenv()
	t.Setenv("DATABASE_CONNECTION", "prod")
	t.Setenv("DATABASE_URL", "postgres://dev-db/railway")

	_, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL"))
	if err == nil {
		t.Fatal("expected error when DATABASE_URL_PRODUCTION is unset")
	}
}

func TestResolveDatabaseURLDev(t *testing.T) {
	os.Clearenv()
	t.Setenv("DATABASE_URL", "postgres://dev-db/railway")
	t.Setenv("DATABASE_URL_PRODUCTION", "postgres://prod-db/railway")

	t.Setenv("DATABASE_CONNECTION", "dev")
	u, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "postgres://dev-db/railway"; u != want {
		t.Fatalf("dev: got %q, want %q", u, want)
	}

	t.Setenv("DATABASE_CONNECTION", "production")
	if _, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL")); err == nil {
		t.Fatal("expected error for unknown DATABASE_CONNECTION value")
	}
}

func TestResolveDatabaseURLPublicMissingVar(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_CONNECTION", "public")
	t.Setenv("DATABASE_URL", "postgres://x")

	if _, err := resolveDatabaseURLFromEnv(os.Getenv("DATABASE_URL")); err == nil {
		t.Fatal("expected error when DATABASE_PUBLIC_URL is unset")
	}
}

func TestLoadFromEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("HTTP_PORT", "9090")
	t.Setenv("APP_LOG_LEVEL", "debug")
	t.Setenv("DB_MAX_CONNS", "50")
	t.Setenv("DB_SLOW_QUERY_MS", "150")
	t.Setenv("DB_SLOW_QUERY_WARN_MS", "400")
	t.Setenv("DB_QUERY_LOG_SAMPLE_EVERY", "7")
	t.Setenv("TRACK_SESSION_MIN_UPDATE_SEC", "15")
	t.Setenv("SENTRY_ENABLE_LOGS", "false")
	t.Setenv("SENTRY_LOG_LEVEL", "error")
	t.Setenv("SENTRY_ERROR_SAMPLE_RATE", "0.75")
	t.Setenv("SENTRY_TRACES_SAMPLE_RATE", "0.25")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.HTTPPort != "9090" {
		t.Errorf("expected HTTPPort 9090, got %s", cfg.HTTPPort)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("expected LogLevel debug, got %s", cfg.LogLevel)
	}
	if cfg.DBMaxConns != 50 {
		t.Errorf("expected DBMaxConns 50, got %d", cfg.DBMaxConns)
	}
	if cfg.DBSlowQueryMs != 150 {
		t.Errorf("expected DBSlowQueryMs 150, got %d", cfg.DBSlowQueryMs)
	}
	if cfg.DBSlowQueryWarnMs != 400 {
		t.Errorf("expected DBSlowQueryWarnMs 400, got %d", cfg.DBSlowQueryWarnMs)
	}
	if cfg.DBQueryLogSampleEvery != 7 {
		t.Errorf("expected DBQueryLogSampleEvery 7, got %d", cfg.DBQueryLogSampleEvery)
	}
	if cfg.TrackSessionMinUpdateSec != 15 {
		t.Errorf("expected TrackSessionMinUpdateSec 15, got %d", cfg.TrackSessionMinUpdateSec)
	}
	if cfg.SentryEnableLogs || cfg.SentryLogLevel != "error" {
		t.Errorf("unexpected Sentry settings: logs=%t level=%q", cfg.SentryEnableLogs, cfg.SentryLogLevel)
	}
	if cfg.SentryErrorSampleRate != 0.75 || cfg.SentryTracesSampleRate != 0.25 {
		t.Errorf("unexpected Sentry sampling: errors=%v traces=%v", cfg.SentryErrorSampleRate, cfg.SentryTracesSampleRate)
	}
}

func TestValidationRejectsEmptyPort(t *testing.T) {
	clearEnv(t)
	cfg := Config{HTTPPort: "", DatabaseURL: "postgres://x", JWTSecret: "secret", JWTExpiryHours: 1}
	if err := cfg.validate(); err == nil {
		t.Error("expected error for empty HTTP_PORT")
	}
}

func TestProductionRequiresNonDefaultSecret(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")

	_, err := Load()
	if err == nil {
		t.Error("expected error for default JWT_SECRET in production")
	}
}

func TestProductionRejectsDevJWTPlaceholderPrefix(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "dev-secret-change-in-production-min-32-chars-required")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for JWT dev placeholder prefix in production")
	}
}

func TestProductionRejectsSSLModeDisableWithoutOptIn(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=disable")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for sslmode=disable in production")
	}

	t.Setenv("ALLOW_INSECURE_DB_SSL", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected ALLOW_INSECURE_DB_SSL to be rejected in production")
	}
}

func TestDevelopmentAllowsSSLModeDisable(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "dev-secret")
	t.Setenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/linearbits?sslmode=disable")
	if _, err := Load(); err != nil {
		t.Fatalf("expected sslmode=disable to be allowed in development, got: %v", err)
	}
}

func TestNonDevRejectsSSLModeDisable(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "staging")
	t.Setenv("JWT_SECRET", "dev-secret")
	t.Setenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/linearbits?sslmode=disable")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for sslmode=disable when APP_ENV is staging")
	}
}

func TestProductionRejectsMissingSSLMode(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing sslmode in production")
	}
}

func TestProductionRejectsDangerousCORSWildcard(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "*")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for wildcard CORS origin in production")
	}
}

func TestProductionRejectsDebugLogBodies(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")
	t.Setenv("DEBUG_LOG_BODIES", "true")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DEBUG_LOG_BODIES=true in production")
	}
}

func TestMaybeAppendTenantWildcardCORS(t *testing.T) {
	base := []string{"https://proxy.example.com"}
	got := maybeAppendTenantWildcardCORS(base, "localhost")
	if len(got) != 1 || got[0] != base[0] {
		t.Fatalf("unexpected origins for localhost: %v", got)
	}
	got = maybeAppendTenantWildcardCORS(base, "linearbits.com")
	// Expects: base + apex + wildcard = 3 entries (no pos.* subdomain wildcard)
	if len(got) != 3 ||
		got[1] != "https://linearbits.com" ||
		got[2] != "https://*.linearbits.com" {
		t.Fatalf("want apex and tenant wildcard appended, got %v", got)
	}
	got = maybeAppendTenantWildcardCORS(
		[]string{"https://app-dev.linearbits.com", "https://*.linearbits.com"},
		"linearbits.com",
	)
	// Expects: existing 2 + apex (missing) = 3 entries
	if len(got) != 3 ||
		got[0] != "https://app-dev.linearbits.com" ||
		got[1] != "https://*.linearbits.com" ||
		got[2] != "https://linearbits.com" {
		t.Fatalf("want apex appended when missing, got %v", got)
	}
}

func TestIsDevelopment(t *testing.T) {
	cfg := Config{AppEnv: "development"}
	if !cfg.AppEnv.IsDevelopment() {
		t.Error("expected IsDevelopment to be true")
	}
	cfg.AppEnv = "production"
	if cfg.AppEnv.IsDevelopment() {
		t.Error("expected IsDevelopment to be false")
	}
}

func TestValidationRejectsMissingRedisWhenRequired(t *testing.T) {
	cfg := Config{
		HTTPPort:       "8080",
		DatabaseURL:    "postgres://x",
		JWTSecret:      "secret",
		JWTExpiryHours: 1,
		RedisRequired:  true,
		RedisURL:       "",
	}
	if err := cfg.validate(); err == nil {
		t.Error("expected error when REDIS_REQUIRED is true and REDIS_URL is empty")
	}
}

func TestProductionRequiresNonLoopbackRedis(t *testing.T) {
	if err := validateProductionSecurityConfig(&Config{AppEnv: "production"}); err == nil ||
		!strings.Contains(err.Error(), "REDIS_URL is required") {
		t.Fatalf("expected missing REDIS_URL error, got %v", err)
	}

	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	t.Setenv("SENTRY_DSN", "https://mock@sentry.io/123")
	t.Setenv("OTLP_ENDPOINT", "otel-collector:4318")

	t.Setenv("REDIS_URL", "redis://localhost:6379")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "REDIS_URL must not point to localhost") {
		t.Fatalf("expected localhost REDIS_URL error, got %v", err)
	}
}

func TestProductionAllowsDisabledExternalObservability(t *testing.T) {
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
	// External telemetry is opt-in. Startup emits explicit warnings when these
	// are empty, but a monitoring-provider outage or missing DSN must not block
	// an otherwise valid production deployment.
	t.Setenv("SENTRY_DSN", "")
	t.Setenv("OTLP_ENDPOINT", "")
	if _, err := Load(); err != nil {
		t.Fatalf("expected config to load with external observability disabled, got: %v", err)
	}
}

func TestValidationRejectsInvalidDBSlowQueryThresholds(t *testing.T) {
	cfg := Config{
		HTTPPort:          "8080",
		DatabaseURL:       "postgres://x",
		JWTSecret:         "secret",
		JWTExpiryHours:    1,
		DBSlowQueryMs:     300,
		DBSlowQueryWarnMs: 200,
	}
	if err := cfg.validate(); err == nil {
		t.Error("expected error when DB_SLOW_QUERY_WARN_MS < DB_SLOW_QUERY_MS")
	}
}

func TestValidationRejectsNegativeTrackSessionMinUpdateSec(t *testing.T) {
	cfg := Config{
		HTTPPort:                 "8080",
		DatabaseURL:              "postgres://x",
		JWTSecret:                "secret",
		JWTExpiryHours:           1,
		TrackSessionMinUpdateSec: -1,
	}
	if err := cfg.validate(); err == nil {
		t.Error("expected error when TRACK_SESSION_MIN_UPDATE_SEC < 0")
	}
}

func TestLoadRejectsMalformedEnv(t *testing.T) {
	for _, tc := range []struct{ key, val string }{
		{"DB_SLOW_QUERY_MS", "not-an-int"},
		{"REDIS_REQUIRED", "yes please"},
		{"TRACE_SAMPLE_RATIO", "ten percent"},
		{"DB_MAX_CONNS", "99999999999"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("JWT_SECRET", "test-secret")
			t.Setenv(tc.key, tc.val)
			if _, err := Load(); err == nil {
				t.Fatalf("expected Load to reject %s=%q", tc.key, tc.val)
			}
		})
	}
}

func TestLoadRequiresAppEnv(t *testing.T) {
	for _, raw := range []string{"", "dev", "prod", "Production"} {
		clearEnv(t)
		t.Setenv("JWT_SECRET", "test-secret")
		t.Setenv("APP_ENV", raw)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
			t.Fatalf("APP_ENV=%q: expected Load to fail on APP_ENV, got %v", raw, err)
		}
	}
}

func TestLoadRequiresEncryptionKey(t *testing.T) {
	emptySecrets := filepath.Join(t.TempDir(), ".secrets.yaml")
	if err := os.WriteFile(emptySecrets, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "not-hex", "0101"} {
		clearEnv(t)
		t.Setenv("SECRETS_YAML_PATH", emptySecrets)
		t.Setenv("JWT_SECRET", "test-secret")
		t.Setenv("APP_ENCRYPTION_KEY", raw)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "APP_ENCRYPTION_KEY") {
			t.Fatalf("APP_ENCRYPTION_KEY=%q: expected Load to fail, got %v", raw, err)
		}
	}
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	cfg, err := Load()
	if err != nil || len(cfg.EncryptionKey) != 32 {
		t.Fatalf("valid key: len=%d err=%v", len(cfg.EncryptionKey), err)
	}
}

func TestPreviousEncryptionKeys(t *testing.T) {
	old, older := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	load := func(previous string) (Config, error) {
		clearEnv(t)
		t.Setenv("JWT_SECRET", "test-secret")
		t.Setenv("APP_ENCRYPTION_KEY_PREVIOUS", previous)
		return Load()
	}
	cfg, err := load(" " + old + ", " + older + " ,")
	if err != nil || len(cfg.EncryptionKeysPrevious) != 2 || cfg.EncryptionKeysPrevious[0][0] != 0xab {
		t.Fatalf("two previous keys: got %d, err=%v", len(cfg.EncryptionKeysPrevious), err)
	}
	if cfg, err = load(""); err != nil || len(cfg.EncryptionKeysPrevious) != 0 {
		t.Fatalf("none: got %d, err=%v", len(cfg.EncryptionKeysPrevious), err)
	}
	for name, raw := range map[string]string{
		"not hex": "nope", "too short": "abab", "the current key again": testEncryptionKeyHex, "one twice": old + "," + old,
	} {
		if _, err := load(raw); err == nil || !strings.Contains(err.Error(), "APP_ENCRYPTION_KEY_PREVIOUS") {
			t.Errorf("%s: err = %v, want a refusal that names the setting", name, err)
		}
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	os.Clearenv()
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_ENCRYPTION_KEY", testEncryptionKeyHex)
	t.Setenv("JWT_SECRET", "test-secret")
	// Shadow any developer .secrets.yaml that would supply database_url.
	emptySecrets := filepath.Join(t.TempDir(), ".secrets.yaml")
	if err := os.WriteFile(emptySecrets, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SECRETS_YAML_PATH", emptySecrets)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected missing DATABASE_URL to fail Load, got %v", err)
	}
}
