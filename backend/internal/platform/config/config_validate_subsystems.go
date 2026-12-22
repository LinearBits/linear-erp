package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

type configValidator func(*Config) error

func validateAppEnv(c *Config) error {
	_, err := ParseEnv(string(c.AppEnv))
	return err
}

func validateEncryptionKey(c *Config) error {
	if len(c.EncryptionKey) != secretbox.KeySize {
		return fmt.Errorf("APP_ENCRYPTION_KEY is required (generate with: openssl rand -hex 32)")
	}
	return nil
}

func orderedConfigValidators() []configValidator {
	return []configValidator{
		validateAppEnv,
		validateEncryptionKey,
		validateCoreConfig,
		validateProductionInfraConfig,
		validateDevelopmentDBConfig,
		validateRuntimeConstraintConfig,
		validateStorageConfig,
		validateReportingJobConfig,
		validateDevelopmentAuthWarnings,
		validateCORSConfig,
		validateProductionSecurityConfig,
		validateRedisRequirementConfig,
		validateIntegrationPairs,
	}
}

func validateCoreConfig(c *Config) error {
	if strings.TrimSpace(c.HTTPPort) == "" {
		return fmt.Errorf("HTTP_PORT cannot be empty")
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("DATABASE_URL cannot be empty")
	}
	if strings.TrimSpace(c.JWTSecret) != "" {
		return nil
	}
	// A new secret on every start logs every session out. Only an explicit
	// local opt-in, or the test environment, may run without JWT_SECRET.
	if c.AppEnv == EnvTest || (c.AppEnv.IsDevelopment() && strings.TrimSpace(os.Getenv("ALLOW_EPHEMERAL_JWT")) == "1") {
		c.JWTSecret = generateRandomDevSecret()
		ctx := logging.RootContext("config", "validate")
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"config.jwt_secret.auto_generated",
			slog.String(
				"hint",
				"JWT_SECRET auto-generated; set it explicitly so sessions survive a restart",
			),
		)
		return nil
	}
	if c.AppEnv.IsProductionLike() {
		return fmt.Errorf("JWT_SECRET cannot be empty in production or staging; set via environment variable")
	}
	return fmt.Errorf("JWT_SECRET is required; set it explicitly (ALLOW_EPHEMERAL_JWT=1 only for a disposable local process)")
}

func isSingleUnitMode() bool {
	v := strings.TrimSpace(os.Getenv("SINGLE_UNIT"))
	return v == "1" || strings.EqualFold(v, "true")
}

func validateProductionInfraConfig(c *Config) error {
	if !c.AppEnv.IsProductionLike() {
		return nil
	}
	singleUnitEmbedded := c.EmbeddedMode && isSingleUnitMode()
	if strings.TrimSpace(c.JWTPrivateKey) == "" || strings.TrimSpace(c.JWTPublicKey) == "" {
		return fmt.Errorf("JWT_PRIVATE_KEY and JWT_PUBLIC_KEY must be set in production or staging")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf(
			"JWT_SECRET must be at least 32 characters in production or staging (got %d)",
			len(c.JWTSecret),
		)
	}
	if strings.HasPrefix(c.JWTSecret, "dev-secret-change-in-production") ||
		strings.Contains(c.JWTSecret, "REPLACE_ME") ||
		c.JWTSecret == "changeme" {
		return fmt.Errorf(
			"JWT_SECRET must be changed from default; use a cryptographically random 64+ character secret in production or staging",
		)
	}
	if c.DebugLogBodies {
		return fmt.Errorf("DEBUG_LOG_BODIES must not be enabled in production or staging")
	}
	if !singleUnitEmbedded {
		if err := validateProductionDBSSL(c); err != nil {
			return err
		}
		if strings.Contains(c.DatabaseURL, "postgres:postgres@") {
			return fmt.Errorf(
				"DATABASE_URL must not use default postgres:postgres credentials in production or staging",
			)
		}
		// Embedded hosts own the shared database's backup schedule and storage.
		if !c.EmbeddedMode && strings.TrimSpace(c.BackupS3Bucket) == "" {
			return fmt.Errorf("BACKUP_S3_BUCKET is required in production or staging so backups are not only on ephemeral disk")
		}
		if !c.EmbeddedMode && strings.TrimSpace(c.BackupS3Region) == "" {
			return fmt.Errorf("BACKUP_S3_REGION is required in production or staging when BACKUP_S3_BUCKET is set")
		}
	}
	if err := validateMTLSConfig(c); err != nil {
		return err
	}
	return nil
}

func validateDevelopmentDBConfig(c *Config) error {
	if c.AppEnv.IsProductionLike() {
		return nil
	}
	return validateDevelopmentDBSSL(c)
}

func validateRuntimeConstraintConfig(c *Config) error {
	if c.JWTExpiryHours <= 0 {
		return fmt.Errorf("JWT_EXPIRY_HOURS must be positive")
	}
	return c.validateCommonConstraints()
}

func validateStorageConfig(c *Config) error {
	for _, item := range []struct{ key, value string }{
		{"S3_URL_STYLE", c.S3URLStyle},
		{"BACKUP_S3_URL_STYLE", c.BackupS3URLStyle},
	} {
		switch strings.ToLower(strings.TrimSpace(item.value)) {
		case "", "path", "virtual":
		default:
			return fmt.Errorf("%s must be path or virtual", item.key)
		}
	}
	p := strings.TrimSpace(c.StorageProvider)
	// Local disk is wiped on every ephemeral cloud deploy; production uploads must go to S3
	// unless embedded single-unit self-hosting persists a local volume intentionally.
	if c.AppEnv.IsProductionLike() && !(c.EmbeddedMode && isSingleUnitMode()) && p != "s3" {
		return fmt.Errorf("STORAGE_PROVIDER must be s3 in %s", c.AppEnv)
	}
	if p == "s3" && strings.TrimSpace(c.S3Bucket) == "" {
		return fmt.Errorf("S3_BUCKET is required when STORAGE_PROVIDER is s3")
	}
	return nil
}

func validateReportingJobConfig(c *Config) error {
	if !c.ScheduledReportsEnabled {
		return nil
	}
	if strings.TrimSpace(c.ScheduledReportsTenantID) == "" {
		return fmt.Errorf("SCHEDULED_REPORTS_TENANT_ID is required when SCHEDULED_REPORTS_ENABLED is true")
	}
	if strings.TrimSpace(c.ScheduledReportsRecipients) == "" {
		return fmt.Errorf("SCHEDULED_REPORTS_RECIPIENTS is required when SCHEDULED_REPORTS_ENABLED is true")
	}
	if !ScheduledReportTypes[c.ScheduledReportsReportType] {
		return fmt.Errorf("SCHEDULED_REPORTS_REPORT_TYPE %q is not a scheduled report type", c.ScheduledReportsReportType)
	}
	return nil
}

// ScheduledReportTypes are the reports the scheduled report job can send.
var ScheduledReportTypes = map[string]bool{
	"profit_loss": true, "balance_sheet": true, "trial_balance": true, "cash_flow": true,
	"ar_aging": true, "ap_aging": true, "inventory_valuation": true, "transaction_report": true,
}

func validateDevelopmentAuthWarnings(c *Config) error {
	if c.AppEnv.IsProductionLike() || len(c.JWTSecret) == 0 || len(c.JWTSecret) >= 32 {
		return nil
	}
	ctx := logging.RootContext("config", "validate")
	logging.InfraEvent(ctx, slog.LevelWarn, "config.warn.jwt_short_dev")
	return nil
}

func validateCORSConfig(c *Config) error {
	for _, origin := range c.CORSOrigins {
		if !IsDangerousCORSWildcard(origin) {
			continue
		}
		ctx := logging.RootContext("config", "validate")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "config.warn.cors_wildcard",
			slog.String("origin", origin),
		)
	}

	if !c.AppEnv.IsProductionLike() {
		return nil
	}
	singleUnitEmbedded := c.EmbeddedMode && isSingleUnitMode()
	for _, origin := range c.CORSOrigins {
		if IsDangerousCORSWildcard(origin) {
			return fmt.Errorf(
				"CORS_ORIGINS must not contain wildcard origins in production or staging (found %q)",
				origin,
			)
		}
		if singleUnitEmbedded {
			continue
		}
		if strings.Contains(origin, "localhost") || strings.Contains(origin, "127.0.0.1") ||
			strings.Contains(origin, "::1") {
			return fmt.Errorf(
				"CORS_ORIGINS must not contain localhost/loopback hosts in production or staging (found %q)",
				origin,
			)
		}
		if strings.HasPrefix(origin, "http://") {
			return fmt.Errorf("CORS_ORIGINS must use HTTPS in production or staging (found %q)", origin)
		}
	}
	if len(c.CORSOrigins) == 0 {
		return fmt.Errorf("CORS_ORIGINS must be explicitly set in production or staging")
	}
	if len(c.CORSOrigins) > 10 {
		ctx := logging.RootContext("config", "validate")
		logging.InfraEvent(
			ctx, slog.LevelWarn, "config.warn.cors_many",
			slog.Int("count", len(c.CORSOrigins)),
		)
	}
	return nil
}

func validateProductionSecurityConfig(c *Config) error {
	if !c.AppEnv.IsProductionLike() {
		return nil
	}
	singleUnitEmbedded := c.EmbeddedMode && isSingleUnitMode()
	if (!c.EmbeddedMode || c.RedisRequired) && c.RedisURL == "" {
		return fmt.Errorf("REDIS_URL is required in production or staging for durable auth revocation and idempotency")
	}
	if c.RedisURL != "" && (strings.Contains(c.RedisURL, "localhost") || strings.Contains(c.RedisURL, "127.0.0.1") ||
		strings.Contains(c.RedisURL, "::1")) {
		return fmt.Errorf("REDIS_URL must not point to localhost or loopback in production or staging")
	}
	if strings.TrimSpace(os.Getenv("AUTH_DISABLE_MFA")) == "1" {
		return fmt.Errorf("AUTH_DISABLE_MFA cannot be enabled in production or staging")
	}
	if strings.TrimSpace(os.Getenv("ALLOW_SETUP_ADMIN")) == "true" {
		return fmt.Errorf("ALLOW_SETUP_ADMIN cannot be enabled in production or staging")
	}
	if prev := c.JWTSecretPrevious; prev != "" && len(prev) < 32 {
		return fmt.Errorf("JWT_SECRET_PREVIOUS must be at least 32 characters in production or staging")
	}
	if strings.TrimSpace(c.StripeSecretKey) != "" && strings.TrimSpace(c.StripeWebhookSecret) == "" {
		return fmt.Errorf("STRIPE_WEBHOOK_SECRET is required in production or staging when STRIPE_SECRET_KEY is set")
	}
	if strings.TrimSpace(c.StripeSecretKey) == "" && strings.TrimSpace(c.StripeWebhookSecret) != "" {
		return fmt.Errorf("STRIPE_SECRET_KEY is required in production or staging when STRIPE_WEBHOOK_SECRET is set")
	}
	if !singleUnitEmbedded {
		// Embedded mode does not mount ERP's standalone login/captcha endpoints.
		if !c.EmbeddedMode && (strings.TrimSpace(c.TurnstileSiteKey) == "" || strings.TrimSpace(c.TurnstileSecret) == "") {
			return fmt.Errorf("TURNSTILE_SITE_KEY and TURNSTILE_SECRET are required in production or staging")
		}
		if strings.TrimSpace(c.MetricsBearerToken) == "" {
			return fmt.Errorf("METRICS_BEARER_TOKEN is required in production or staging")
		}
		// Embedded webhooks stay disabled until configured: registration and
		// delivery both reject a missing production allowlist in ValidateWebhookURL.
		if !c.EmbeddedMode && strings.TrimSpace(os.Getenv("WEBHOOK_ALLOWED_HOSTS")) == "" {
			return fmt.Errorf("WEBHOOK_ALLOWED_HOSTS is required in production or staging")
		}
	}
	return nil
}

// validateIntegrationPairs rejects half-configured credentials, which would
// otherwise fail only on the first send instead of at boot.
func validateIntegrationPairs(c *Config) error {
	pairs := []struct{ a, aVal, b, bVal string }{
		{"TWILIO_ACCOUNT_SID", c.TwilioAccountSID, "TWILIO_AUTH_TOKEN", c.TwilioAuthToken},
		{"S3_ACCESS_KEY_ID", c.S3AccessKeyID, "S3_SECRET_ACCESS_KEY", c.S3SecretAccessKey},
		{"BACKUP_S3_ACCESS_KEY_ID", c.BackupS3AccessKeyID, "BACKUP_S3_SECRET_ACCESS_KEY", c.BackupS3SecretAccessKey},
		{"TURNSTILE_SITE_KEY", c.TurnstileSiteKey, "TURNSTILE_SECRET", c.TurnstileSecret},
		{"OIDC_CLIENT_ID", c.OIDCClientID, "OIDC_CLIENT_SECRET", c.OIDCClientSecret},
	}
	if c.AppEnv.IsProductionLike() {
		if strings.TrimSpace(c.OIDCIssuer) != "" && (strings.TrimSpace(c.OIDCClientID) == "" || strings.TrimSpace(c.OIDCClientSecret) == "") {
			return fmt.Errorf("OIDC_CLIENT_ID and OIDC_CLIENT_SECRET are required when OIDC_ISSUER is set")
		}
		if strings.TrimSpace(c.OpenAIAPIKey) != "" && strings.TrimSpace(c.OpenAIModel) == "" {
			return fmt.Errorf("OPENAI_MODEL is required when OPENAI_API_KEY is set")
		}
		if strings.TrimSpace(c.GeminiAPIKey) != "" && strings.TrimSpace(c.GeminiModel) == "" {
			return fmt.Errorf("GEMINI_MODEL is required when GEMINI_API_KEY is set")
		}
		if strings.TrimSpace(c.AnthropicAPIKey) != "" && strings.TrimSpace(c.AnthropicModel) == "" {
			return fmt.Errorf("ANTHROPIC_MODEL is required when ANTHROPIC_API_KEY is set")
		}
	}
	// A named default provider must be one the platform can call: a typo or a
	// missing key would otherwise fall back to another provider in silence.
	if c.AIProvider != "" {
		key, known := map[string]struct{ env, value string }{
			"anthropic": {"ANTHROPIC_API_KEY", c.AnthropicAPIKey},
			"gemini":    {"GEMINI_API_KEY", c.GeminiAPIKey},
			"openai":    {"OPENAI_API_KEY", c.OpenAIAPIKey},
		}[c.AIProvider]
		if !known {
			return fmt.Errorf("AI_PROVIDER must be anthropic, gemini or openai")
		}
		if strings.TrimSpace(key.value) == "" {
			return fmt.Errorf("%s is required when AI_PROVIDER is %s", key.env, c.AIProvider)
		}
	}
	for _, p := range pairs {
		if (strings.TrimSpace(p.aVal) == "") != (strings.TrimSpace(p.bVal) == "") {
			return fmt.Errorf("%s and %s must be set together", p.a, p.b)
		}
	}
	return nil
}

func validateRedisRequirementConfig(c *Config) error {
	if c.RedisRequired && strings.TrimSpace(c.RedisURL) == "" {
		return fmt.Errorf("REDIS_REQUIRED is true but REDIS_URL is empty")
	}
	return nil
}
