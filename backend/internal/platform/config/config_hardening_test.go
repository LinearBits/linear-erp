package config

import (
	"strings"
	"testing"
	"time"
)

func setValidProductionEnv(t *testing.T) {
	t.Helper()
	clearEnv(t)
	setProductionLikeTestEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("DATABASE_URL", "postgres://user:pass@db.example.com:5432/app?sslmode=require")
	t.Setenv("CORS_ORIGINS", "https://web.example.com")
}

func TestProductionLoadHardening(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{name: "baseline loads"},
		{
			name:    "local disk storage",
			env:     map[string]string{"STORAGE_PROVIDER": "local"},
			wantErr: "STORAGE_PROVIDER must be s3",
		},
		{
			name:    "read replica without TLS",
			env:     map[string]string{"DATABASE_READ_URL": "postgres://u:p@replica.example.com:5432/app?sslmode=disable"},
			wantErr: "DATABASE_READ_URL must use sslmode=require",
		},
		{
			name:    "read replica missing sslmode",
			env:     map[string]string{"DATABASE_READ_URL": "postgres://u:p@replica.example.com:5432/app"},
			wantErr: "DATABASE_READ_URL must include sslmode",
		},
		{
			name: "read replica with TLS",
			env:  map[string]string{"DATABASE_READ_URL": "postgres://u:p@replica.example.com:5432/app?sslmode=verify-full"},
		},
		{
			name:    "stripe key without webhook secret",
			env:     map[string]string{"STRIPE_SECRET_KEY": "sk_live_x"},
			wantErr: "STRIPE_WEBHOOK_SECRET is required",
		},
		{
			name: "stripe key with webhook secret",
			env:  map[string]string{"STRIPE_SECRET_KEY": "sk_live_x", "STRIPE_WEBHOOK_SECRET": "whsec_x"},
		},
		{
			name:    "setup admin enabled",
			env:     map[string]string{"ALLOW_SETUP_ADMIN": "true"},
			wantErr: "ALLOW_SETUP_ADMIN cannot be enabled",
		},
		{
			name:    "short previous JWT secret",
			env:     map[string]string{"JWT_SECRET_PREVIOUS": "short"},
			wantErr: "JWT_SECRET_PREVIOUS must be at least 32 characters",
		},
		{
			name:    "route budget above outer request timeout",
			env:     map[string]string{"EXPORT_TIMEOUT_SECONDS": "300"},
			wantErr: "EXPORT_TIMEOUT_SECONDS (300) must not exceed DEFAULT_TIMEOUT_SECONDS",
		},
		{
			name:    "write deadline not above request timeout",
			env:     map[string]string{"HTTP_WRITE_TIMEOUT": "120"},
			wantErr: "HTTP_WRITE_TIMEOUT (2m0s) must be greater than DEFAULT_TIMEOUT_SECONDS",
		},
		{
			name:    "zero statement timeout",
			env:     map[string]string{"DB_STATEMENT_TIMEOUT_MS": "0"},
			wantErr: "DB_STATEMENT_TIMEOUT_MS must be positive",
		},
		{
			name:    "zero connect timeout",
			env:     map[string]string{"DB_CONNECT_TIMEOUT_SECONDS": "0"},
			wantErr: "DB_CONNECT_TIMEOUT_SECONDS must be positive",
		},
		{
			name:    "zero shutdown drain",
			env:     map[string]string{"SHUTDOWN_TIMEOUT_SECONDS": "0"},
			wantErr: "SHUTDOWN_TIMEOUT_SECONDS must be positive",
		},
		{
			name:    "zero audit workers",
			env:     map[string]string{"AUDIT_WORKERS": "0"},
			wantErr: "AUDIT_WORKERS must be positive",
		},
		{
			name:    "zero outbox batch",
			env:     map[string]string{"OUTBOX_BATCH_SIZE": "0"},
			wantErr: "OUTBOX_BATCH_SIZE must be positive",
		},
		{
			name:    "missing offsite backup bucket",
			env:     map[string]string{"BACKUP_S3_BUCKET": ""},
			wantErr: "BACKUP_S3_BUCKET is required",
		},
		{
			name:    "missing offsite backup region",
			env:     map[string]string{"BACKUP_S3_REGION": ""},
			wantErr: "BACKUP_S3_REGION is required",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setValidProductionEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Load() error: %v", err)
				}
				if !cfg.RedisRequired {
					t.Fatal("production must force RedisRequired")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load() error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadDefaultsKeepRouteBudgetsInsideRequestTimeout(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if got := cfg.RequestTimeout(); got != 120*time.Second {
		t.Fatalf("RequestTimeout() = %s, want 2m0s", got)
	}
	if cfg.HTTPWriteTimeout <= cfg.RequestTimeout() {
		t.Fatalf("HTTPWriteTimeout %s must exceed RequestTimeout %s", cfg.HTTPWriteTimeout, cfg.RequestTimeout())
	}
	if cfg.DBStatementTimeoutMs != 30000 || cfg.DBConnectTimeout != 5*time.Second {
		t.Fatalf("unexpected DB timeouts: statement=%dms connect=%s", cfg.DBStatementTimeoutMs, cfg.DBConnectTimeout)
	}
	if cfg.RedisRequired {
		t.Fatal("development must not force RedisRequired")
	}
	// Readiness delay, drain and the 30s resource close must fit Railway's
	// 60s draining window.
	if cfg.ShutdownReadinessDelay+cfg.ShutdownTimeout+30*time.Second > 60*time.Second {
		t.Fatalf("readiness delay %s + drain %s + 30s resource close exceed 60s", cfg.ShutdownReadinessDelay, cfg.ShutdownTimeout)
	}
}

func TestLoadReadsWorkflowIntegrationTokens(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	want := map[string]string{
		"TAVILY_API_KEY":           "tvly",
		"DISCORD_BOT_TOKEN":        "discord",
		"TELEGRAM_BOT_TOKEN":       "telegram",
		"SLACK_BOT_TOKEN":          "slack",
		"WHATSAPP_ACCESS_TOKEN":    "wa-token",
		"WHATSAPP_PHONE_NUMBER_ID": "wa-phone",
	}
	for k, v := range want {
		t.Setenv(k, v)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	got := map[string]string{
		"TAVILY_API_KEY":           cfg.GetTavilyAPIKey(),
		"DISCORD_BOT_TOKEN":        cfg.GetDiscordBotToken(),
		"TELEGRAM_BOT_TOKEN":       cfg.GetTelegramBotToken(),
		"SLACK_BOT_TOKEN":          cfg.GetSlackBotToken(),
		"WHATSAPP_ACCESS_TOKEN":    cfg.GetWhatsAppAccessToken(),
		"WHATSAPP_PHONE_NUMBER_ID": cfg.GetWhatsAppPhoneNumberID(),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestEmbeddedSingleUnitProductionOptionalRedisAndLocalStorage(t *testing.T) {
	clearEnv(t)
	t.Setenv("SINGLE_UNIT", "true")
	t.Setenv("JWT_PRIVATE_KEY", testJWTPrivateKeyPEM)
	t.Setenv("JWT_PUBLIC_KEY", testJWTPublicKeyPEM)
	t.Setenv("JWT_SECRET", "this-is-a-long-production-secret-for-testing-123456")
	t.Setenv("APP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	cfg, err := LoadEmbedded(EmbeddedOptions{
		AppEnv:         "production",
		HTTPPort:       "8070",
		DatabaseURL:    "postgres://linear_pad:pass@postgres:5432/linear_pad?sslmode=disable",
		AllowedOrigins: []string{"http://localhost:8080", "http://127.0.0.1:8080"},
	})
	if err != nil {
		t.Fatalf("LoadEmbedded single-unit production error: %v", err)
	}
	if cfg.RedisURL != "" || cfg.RedisRequired {
		t.Fatalf("expected optional empty Redis in unset embedded mode, got url=%q required=%v", cfg.RedisURL, cfg.RedisRequired)
	}
	if cfg.StorageProvider != "local" {
		t.Fatalf("expected local storage allowed in single-unit embedded mode, got %q", cfg.StorageProvider)
	}
}
