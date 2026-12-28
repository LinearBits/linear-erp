package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// yamlKeyToEnv maps lowercase YAML keys in .secrets.yaml to the corresponding
// environment variable name.  Only keys listed here are accepted; unknown keys
// in the YAML file are silently ignored so that operators cannot accidentally
// inject unexpected config through the secrets file.
//
//nolint:gosec // G101: YAML-key-to-env-var mapping, not credentials.
var yamlKeyToEnv = map[string]string{
	// Database
	"postgres_password": "POSTGRES_PASSWORD",
	"database_url":      "DATABASE_URL",

	// Auth
	"jwt_secret":                  "JWT_SECRET",
	"jwt_secret_previous":         "JWT_SECRET_PREVIOUS",
	"app_encryption_key":          "APP_ENCRYPTION_KEY",
	"app_encryption_key_previous": "APP_ENCRYPTION_KEY_PREVIOUS",

	// Redis
	"redis_password": "REDIS_PASSWORD",

	// Seeding
	"seed_dev_user_password":  "SEED_DEV_USER_PASSWORD",
	"seed_demo_user_password": "SEED_DEMO_USER_PASSWORD",

	// Platform operator login
	"platform_username": "PLATFORM_USERNAME",
	"platform_password": "PLATFORM_PASSWORD",

	// Integrations
	"openai_api_key":              "OPENAI_API_KEY",
	"gemini_api_key":              "GEMINI_API_KEY",
	"anthropic_api_key":           "ANTHROPIC_API_KEY",
	"twilio_account_sid":          "TWILIO_ACCOUNT_SID",
	"twilio_auth_token":           "TWILIO_AUTH_TOKEN",
	"twilio_from_number":          "TWILIO_FROM_NUMBER",
	"smtp_pass":                   "SMTP_PASS",
	"resend_api_key":              "RESEND_API_KEY",
	"turnstile_secret":            "TURNSTILE_SECRET",
	"s3_access_key_id":            "S3_ACCESS_KEY_ID",
	"s3_secret_access_key":        "S3_SECRET_ACCESS_KEY",
	"backup_s3_access_key_id":     "BACKUP_S3_ACCESS_KEY_ID",
	"backup_s3_secret_access_key": "BACKUP_S3_SECRET_ACCESS_KEY",

	// Observability
	"grafana_password": "GRAFANA_PASSWORD",
}

// loadSecretsYAML attempts to read a .secrets.yaml file and set environment
// variables for any recognised keys that are not already set.  It is designed
// to be called early in [Load] before env-based config parsing so that YAML
// values act as defaults — environment variables always win.
//
// Search order for the YAML file:
//  1. SECRETS_YAML_PATH env var  (explicit override)
//  2. Current working directory  (.secrets.yaml)
//  3. Parent of cwd              (../.secrets.yaml)
//
// Sibling checkouts are never consulted so the unified linear-pad backend cannot
// accidentally inherit credentials from an external linear-erp directory.
//
// If no file is found the function returns silently — this is expected in
// production and CI where secrets come from env vars exclusively.
func loadSecretsYAML() {
	path := findSecretsYAML()
	if path == "" {
		return
	}

	data, err := os.ReadFile(path)
	if err != nil {
		ctx := logging.RootContext("config", "secrets_yaml")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "config.secrets_yaml.read_error",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return
	}

	var secrets map[string]any
	if err := yaml.Unmarshal(data, &secrets); err != nil {
		ctx := logging.RootContext("config", "secrets_yaml")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "config.secrets_yaml.parse_error",
			slog.String("path", path),
			slog.String("error", err.Error()),
		)
		return
	}

	applied := 0
	for yamlKey, raw := range secrets {
		envKey, ok := yamlKeyToEnv[strings.ToLower(yamlKey)]
		if !ok {
			continue // unknown key — skip silently
		}
		value := yamlValueToString(raw)
		if value == "" {
			continue // empty value — skip
		}
		// Environment variables always take precedence.
		if existing := os.Getenv(envKey); existing != "" {
			continue
		}
		os.Setenv(envKey, value) // #nosec G104 — best-effort for dev config
		applied++
	}

	if applied > 0 {
		ctx := logging.RootContext("config", "secrets_yaml")
		logging.InfraEvent(
			ctx, slog.LevelInfo, "config.secrets_yaml.loaded",
			slog.String("path", path),
			slog.Int("applied", applied),
		)
	}
}

// findSecretsYAML returns the path to the first .secrets.yaml found, or "".
func findSecretsYAML() string {
	// Explicit override
	if p := strings.TrimSpace(os.Getenv("SECRETS_YAML_PATH")); p != "" {
		//nolint:gosec // G703: configured secrets YAML file path check.
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// Discovery is a local-dev convenience; staging and production take
	// secrets from the environment (or an explicit SECRETS_YAML_PATH), so a
	// stray checkout never becomes a config source.
	if !ProcessEnv().IsLocal() {
		return ""
	}
	cwd, err := os.Getwd()
	if err != nil {
		ctx := logging.RootContext("config", "secrets_yaml")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "config.secrets_yaml.getwd_error",
			logging.ErrorAttr(err),
		)
		return ""
	}

	candidates := []string{
		filepath.Join(cwd, ".secrets.yaml"),
		filepath.Join(filepath.Dir(cwd), ".secrets.yaml"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

// yamlValueToString converts a YAML value (which may be string, int, float, bool)
// to its string representation suitable for os.Setenv.
func yamlValueToString(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case int:
		return fmt.Sprintf("%d", val)
	case int64:
		return fmt.Sprintf("%d", val)
	case float64:
		// YAML parses bare numbers as float64; use %g for clean formatting
		return fmt.Sprintf("%g", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", val)
	}
}
