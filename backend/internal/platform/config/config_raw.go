package config

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// configRaw maps environment variables to scalar types (github.com/caarlos0/env/v11).
// Durations in [Config] are assembled from minute/second/hour integer fields here.
type configRaw struct {
	AppEnv             string `env:"APP_ENV"`
	AppName            string `env:"APP_NAME"                           envDefault:"linear-erp-backend"`
	AppBaseDomain      string `env:"APP_BASE_DOMAIN"                    envDefault:"localhost"`
	MaxOwnedWorkspaces int    `env:"ERP_MAX_OWNED_WORKSPACES"           envDefault:"5"`
	HTTPPort           string `env:"HTTP_PORT"                          envDefault:"8081"`
	MTLSEnabled        bool   `env:"MTLS_ENABLED"                       envDefault:"false"`
	MTLSCertFile       string `env:"MTLS_CERT_FILE"                     envDefault:""`
	MTLSKeyFile        string `env:"MTLS_KEY_FILE"                      envDefault:""`
	MTLSClientCAFile   string `env:"MTLS_CLIENT_CA_FILE"                envDefault:""`
	SPIFFETrustDomain  string `env:"SPIFFE_TRUST_DOMAIN"                envDefault:""`
	// The HTTP drain budget; resource close gets another 30s after it. The
	// default keeps the whole shutdown inside Railway's 60s draining window.
	ShutdownTimeoutSeconds int `env:"SHUTDOWN_TIMEOUT_SECONDS"           envDefault:"20"`
	// Seconds /readyz reports draining before the HTTP drain starts, so the
	// proxy (which re-resolves every 5 s) stops sending new requests first.
	ShutdownReadinessDelaySeconds int    `env:"SHUTDOWN_READINESS_DELAY_SECONDS" envDefault:"5"`
	LogLevel                      string `env:"APP_LOG_LEVEL"                      envDefault:"info"`
	// No default: an unset DATABASE_URL fails Load.
	DatabaseURL                string  `env:"DATABASE_URL"`
	DatabaseReadURL            string  `env:"DATABASE_READ_URL"                  envDefault:""`
	OwnerDatabaseURL           string  `env:"OWNER_DATABASE_URL"                 envDefault:""`
	DatabaseJobsMaxConns       int32   `env:"DATABASE_JOBS_MAX_CONNS"            envDefault:"15"`
	RLSBypassDatabaseURL       string  `env:"RLS_BYPASS_DATABASE_URL"            envDefault:""`
	RLSBypassDBMaxConns        int32   `env:"RLS_BYPASS_DB_MAX_CONNS"            envDefault:"5"`
	DBMaxConns                 int32   `env:"DB_MAX_CONNS"                       envDefault:"50"`
	DBMinConns                 int32   `env:"DB_MIN_CONNS"                       envDefault:"5"`
	DBMaxConnLifetimeMinutes   int     `env:"DB_MAX_CONN_LIFETIME_MINUTES"       envDefault:"60"`
	DBMaxConnIdleMinutes       int     `env:"DB_MAX_CONN_IDLE_TIME_MINUTES"      envDefault:"15"`
	DBConnectTimeoutSeconds    int     `env:"DB_CONNECT_TIMEOUT_SECONDS"         envDefault:"5"`
	DBHealthCheckPeriodSeconds int     `env:"DB_HEALTH_CHECK_PERIOD_SECONDS"     envDefault:"30"`
	DBStatementTimeoutMs       int     `env:"DB_STATEMENT_TIMEOUT_MS"            envDefault:"30000"`
	DBSSLMode                  string  `env:"DB_SSL_MODE"                        envDefault:""`
	DBSSLCert                  string  `env:"DB_SSL_CERT"                        envDefault:""`
	DBSSLKey                   string  `env:"DB_SSL_KEY"                         envDefault:""`
	DBSSLRootCert              string  `env:"DB_SSL_ROOT_CERT"                   envDefault:""`
	RedisURL                   string  `env:"REDIS_URL"                          envDefault:"redis://localhost:6379"`
	RedisRequired              bool    `env:"REDIS_REQUIRED"                     envDefault:"false"`
	CORSOrigins                string  `env:"CORS_ORIGINS"                       envDefault:"http://localhost:5174,http://127.0.0.1:5174"`
	JWTSecret                  string  `env:"JWT_SECRET"                         envDefault:""`
	JWTPrivateKey              string  `env:"JWT_PRIVATE_KEY"                    envDefault:""`
	JWTPublicKey               string  `env:"JWT_PUBLIC_KEY"                     envDefault:""`
	JWTPrivateKeyPrevious      string  `env:"JWT_PRIVATE_KEY_PREVIOUS"           envDefault:""`
	JWTPublicKeyPrevious       string  `env:"JWT_PUBLIC_KEY_PREVIOUS"            envDefault:""`
	JWTSecretPrevious          string  `env:"JWT_SECRET_PREVIOUS"                envDefault:""`
	FilesSigningKey            string  `env:"FILES_SIGNING_KEY"                  envDefault:""`
	JWTKeyID                   string  `env:"JWT_KID"                            envDefault:""`
	JWTKeyIDPrevious           string  `env:"JWT_KID_PREVIOUS"                   envDefault:""`
	JWTExpiryHours             int     `env:"JWT_EXPIRY_HOURS"                   envDefault:"1"`
	FunctionRateLimitRPM       string  `env:"FUNCTION_RATE_LIMIT_OVERRIDES"      envDefault:""`
	RateLimitPerMin            int     `env:"RATE_LIMIT_PER_MIN"                 envDefault:"1200"`
	APIKeyRateLimitPerMin      int     `env:"API_KEY_RATE_LIMIT_PER_MIN"         envDefault:"300"`
	LoginRateLimit             int     `env:"LOGIN_RATE_LIMIT_PER_MIN"           envDefault:"10"`
	MaxLoginAttempts           int     `env:"MAX_LOGIN_ATTEMPTS"                 envDefault:"5"`
	LoginLockoutWindowMin      int     `env:"LOGIN_LOCKOUT_WINDOW_MINUTES"       envDefault:"5"`
	LoginLockoutDurationMin    int     `env:"LOGIN_LOCKOUT_DURATION_MINUTES"     envDefault:"15"`
	POSDeviceTTLDays           int     `env:"POS_DEVICE_TTL_DAYS"                envDefault:"30"`
	POSSessionTTLMinutes       int     `env:"POS_SESSION_TTL_MINUTES"            envDefault:"30"`
	OTLPEndpoint               string  `env:"OTLP_ENDPOINT"                      envDefault:""`
	TraceSampleRatio           float64 `env:"TRACE_SAMPLE_RATIO"                 envDefault:"0.1"`
	MetricsBearerToken         string  `env:"METRICS_BEARER_TOKEN"               envDefault:""`
	SentryDSN                  string  `env:"SENTRY_DSN"                         envDefault:""`
	SentryEnvironment          string  `env:"SENTRY_ENVIRONMENT"                 envDefault:""`
	SentryEnableLogs           bool    `env:"SENTRY_ENABLE_LOGS"                 envDefault:"true"`
	SentryLogLevel             string  `env:"SENTRY_LOG_LEVEL"                   envDefault:"warn"`
	SentryErrorSampleRate      float64 `env:"SENTRY_ERROR_SAMPLE_RATE"           envDefault:"1"`
	SentryTracesSampleRate     float64 `env:"SENTRY_TRACES_SAMPLE_RATE"          envDefault:"0.1"`
	MaxBodySize                int64   `env:"MAX_BODY_SIZE_BYTES"                envDefault:"1048576"`
	HTTPReadTimeoutSec         int     `env:"HTTP_READ_TIMEOUT"                  envDefault:"30"`
	HTTPWriteTimeoutSec        int     `env:"HTTP_WRITE_TIMEOUT"                 envDefault:"150"`
	HTTPIdleTimeoutSec         int     `env:"HTTP_IDLE_TIMEOUT"                  envDefault:"120"`
	DebugLogBodies             bool    `env:"DEBUG_LOG_BODIES"                   envDefault:"false"`
	LogSuccessSampleEvery      int     `env:"LOG_SUCCESS_SAMPLE_EVERY"           envDefault:"10"`
	LogSlowRequestMs           int     `env:"LOG_SLOW_REQUEST_MS"                envDefault:"1500"`
	LogSuppressHealthMetrics   bool    `env:"LOG_SUPPRESS_HEALTH_METRICS"        envDefault:"true"`
	LogErrorBurstEvery         int     `env:"LOG_ERROR_BURST_EVERY"              envDefault:"1"`
	LogFilePath                string  `env:"LOG_FILE_PATH"                      envDefault:""`
	LogFileLevel               string  `env:"LOG_FILE_LEVEL"                     envDefault:"debug"`
	LogConsoleMode             string  `env:"LOG_CONSOLE_MODE"                   envDefault:"concise"`
	DBSlowQueryMs              int     `env:"DB_SLOW_QUERY_MS"                   envDefault:"100"`
	DBSlowQueryWarnMs          int     `env:"DB_SLOW_QUERY_WARN_MS"              envDefault:"400"`
	DBQueryLogSampleEvery      int     `env:"DB_QUERY_LOG_SAMPLE_EVERY"          envDefault:"20"`
	TrackSessionMinUpdateSec   int     `env:"TRACK_SESSION_MIN_UPDATE_SEC"       envDefault:"20"`
	// SEC-015: Set to 1 when running behind a single nginx/load-balancer reverse proxy in production.
	// Increase only if additional proxy hops exist in your infrastructure.
	HTTPSRedirect                 string `env:"HTTPS_REDIRECT"                     envDefault:"auto"`
	HTTPTrustedProxyCount         int    `env:"HTTP_TRUSTED_PROXY_COUNT"           envDefault:"1"`
	LogHTTPClientMetadata         bool   `env:"LOG_HTTP_CLIENT_METADATA"           envDefault:"true"`
	LogTraceparentHeader          bool   `env:"LOG_TRACEPARENT_HEADER"             envDefault:"true"`
	LogDBPoolStatsOnSlow          bool   `env:"LOG_DB_POOL_STATS_ON_SLOW"          envDefault:"false"`
	LogRateLimitRejectSampleEvery int    `env:"LOG_RATE_LIMIT_REJECT_SAMPLE_EVERY" envDefault:"1"`
	LogDevConsoleShrink           bool   `env:"LOG_DEV_CONSOLE_SHRINK"             envDefault:"true"`
	FileUploadDir                 string `env:"FILE_UPLOAD_DIR"                    envDefault:"./uploads"`
	FileUploadMaxMB               int64  `env:"FILE_UPLOAD_MAX_MB"                 envDefault:"50"`
	AttachmentMaxMB               int64  `env:"ATTACHMENT_MAX_MB"                  envDefault:"20"`
	StorageProvider               string `env:"STORAGE_PROVIDER"                   envDefault:"local"`
	S3Region                      string `env:"S3_REGION"                          envDefault:"us-east-1"`
	S3Bucket                      string `env:"S3_BUCKET"                          envDefault:""`
	S3Prefix                      string `env:"S3_PREFIX"                          envDefault:""`
	S3Endpoint                    string `env:"S3_ENDPOINT"                        envDefault:""`
	S3URLStyle                    string `env:"S3_URL_STYLE"                       envDefault:"path"`
	S3AccessKeyID                 string `env:"S3_ACCESS_KEY_ID"                   envDefault:""`
	S3SecretAccessKey             string `env:"S3_SECRET_ACCESS_KEY"               envDefault:""`
	AppBaseURL                    string `env:"APP_BASE_URL"                       envDefault:""`
	SMTPHost                      string `env:"SMTP_HOST"                          envDefault:""`
	SMTPPort                      int    `env:"SMTP_PORT"                          envDefault:"587"`
	SMTPUser                      string `env:"SMTP_USER"                          envDefault:""`
	SMTPPass                      string `env:"SMTP_PASS"                          envDefault:""`
	SMTPFrom                      string `env:"SMTP_FROM"                          envDefault:"noreply@example.com"`
	WorkspaceMailDailyLimit       int    `env:"WORKSPACE_MAIL_DAILY_LIMIT"         envDefault:"2000"`
	MailReservedSenderNames       string `env:"MAIL_RESERVED_SENDER_NAMES"         envDefault:"ERP Escape,LinearBits"`
	ErrorTypeBaseURL              string `env:"ERROR_TYPE_BASE_URL"                envDefault:"https://errors.example.com/"`
	ResendAPIKey                  string `env:"RESEND_API_KEY"                     envDefault:""`
	OpenAIAPIKey                  string `env:"OPENAI_API_KEY"                     envDefault:""`
	OpenAIModel                   string `env:"OPENAI_MODEL"                       envDefault:"gpt-4o-mini"`
	GeminiAPIKey                  string `env:"GEMINI_API_KEY"                     envDefault:""`
	GeminiModel                   string `env:"GEMINI_MODEL"                       envDefault:"gemini-1.5-flash"`
	AnthropicAPIKey               string `env:"ANTHROPIC_API_KEY"                  envDefault:""`
	AnthropicModel                string `env:"ANTHROPIC_MODEL"                    envDefault:"claude-opus-5-5"`
	AIProvider                    string `env:"AI_PROVIDER"                        envDefault:""`
	TwilioAccountSID              string `env:"TWILIO_ACCOUNT_SID"                 envDefault:""`
	TwilioAuthToken               string `env:"TWILIO_AUTH_TOKEN"                  envDefault:""`
	TwilioFromNumber              string `env:"TWILIO_FROM_NUMBER"                 envDefault:""`
	TurnstileSiteKey              string `env:"TURNSTILE_SITE_KEY"                 envDefault:""`
	TurnstileSecret               string `env:"TURNSTILE_SECRET"                   envDefault:""`
	StripeWebhookSecret           string `env:"STRIPE_WEBHOOK_SECRET"              envDefault:""`
	StripeSecretKey               string `env:"STRIPE_SECRET_KEY"                  envDefault:""`
	OIDCIssuer                    string `env:"OIDC_ISSUER"                        envDefault:""`
	OIDCClientID                  string `env:"OIDC_CLIENT_ID"                     envDefault:""`
	OIDCClientSecret              string `env:"OIDC_CLIENT_SECRET"                 envDefault:""`
	OIDCProviderLabel             string `env:"OIDC_PROVIDER_LABEL"                envDefault:"SSO"`
	OIDCTrustProviderEmail        bool   `env:"OIDC_TRUST_PROVIDER_EMAIL"          envDefault:"false"`
	EncryptionKey                 string `env:"APP_ENCRYPTION_KEY"`
	TavilyAPIKey                  string `env:"TAVILY_API_KEY"                     envDefault:""`
	DiscordBotToken               string `env:"DISCORD_BOT_TOKEN"                  envDefault:""`
	TelegramBotToken              string `env:"TELEGRAM_BOT_TOKEN"                 envDefault:""`
	SlackBotToken                 string `env:"SLACK_BOT_TOKEN"                    envDefault:""`
	WhatsAppAccessToken           string `env:"WHATSAPP_ACCESS_TOKEN"              envDefault:""`
	WhatsAppPhoneNumberID         string `env:"WHATSAPP_PHONE_NUMBER_ID"           envDefault:""`
	ScheduledReportsEnabled       bool   `env:"SCHEDULED_REPORTS_ENABLED"          envDefault:"false"`
	ScheduledReportsIntervalHrs   int    `env:"SCHEDULED_REPORTS_INTERVAL_HOURS"   envDefault:"24"`
	ScheduledReportsReportType    string `env:"SCHEDULED_REPORTS_REPORT_TYPE"      envDefault:"profit_loss"`
	ScheduledReportsRecipients    string `env:"SCHEDULED_REPORTS_RECIPIENTS"       envDefault:""`
	ScheduledReportsTenantID      string `env:"SCHEDULED_REPORTS_TENANT_ID"        envDefault:""`
	ScheduledReportsCompanyID     string `env:"SCHEDULED_REPORTS_COMPANY_ID"       envDefault:""`
	DefaultTimeoutSeconds         int    `env:"DEFAULT_TIMEOUT_SECONDS"            envDefault:"120"`
	CRUDTimeoutSeconds            int    `env:"CRUD_TIMEOUT_SECONDS"               envDefault:"30"`
	ExportTimeoutSeconds          int    `env:"EXPORT_TIMEOUT_SECONDS"             envDefault:"120"`
	FunctionTimeoutSeconds        int    `env:"FUNCTION_TIMEOUT_SECONDS"           envDefault:"60"`
	AITimeoutSeconds              int    `env:"AI_TIMEOUT_SECONDS"                 envDefault:"120"`
	ExportMaxRows                 int64  `env:"EXPORT_MAX_ROWS"                    envDefault:"50000"`
	AuditWorkers                  int    `env:"AUDIT_WORKERS"                      envDefault:"4"`
	AuditQueueSize                int    `env:"AUDIT_QUEUE_SIZE"                   envDefault:"1000"`
	OutboxPollIntervalMs          int    `env:"OUTBOX_POLL_INTERVAL_MS"            envDefault:"5000"`
	OutboxBatchSize               int    `env:"OUTBOX_BATCH_SIZE"                  envDefault:"50"`
	OutboxRetentionHours          int    `env:"OUTBOX_RETENTION_HOURS"             envDefault:"168"`
	AuditRetentionDays            int    `env:"AUDIT_RETENTION_DAYS"               envDefault:"2557"`
	FileRetentionDays             int    `env:"FILE_RETENTION_DAYS"                envDefault:"30"`
	SoftDeleteRetentionDays       int    `env:"SOFT_DELETE_RETENTION_DAYS"         envDefault:"90"`
	BackupDir                     string `env:"BACKUP_DIR"                         envDefault:"./backups"`
	BackupRetentionDays           int    `env:"BACKUP_RETENTION_DAYS"              envDefault:"30"`
	ArchivalEnabled               bool   `env:"ARCHIVAL_ENABLED"                   envDefault:"false"`
	ArchivalIntervalHours         int    `env:"ARCHIVAL_INTERVAL_HOURS"            envDefault:"24"`
	ArchivalRetentionDays         int    `env:"ARCHIVAL_RETENTION_DAYS"            envDefault:"365"`
	ArchivalTables                string `env:"ARCHIVAL_TABLES"                    envDefault:"audit_logs"`
	WorkspaceErasureEnabled       bool   `env:"WORKSPACE_ERASURE_ENABLED"          envDefault:"false"`
	WorkspaceDeletionGraceDays    int    `env:"WORKSPACE_DELETION_GRACE_DAYS"      envDefault:"30"`
	WorkspaceExportKeepDays       int    `env:"WORKSPACE_EXPORT_KEEP_DAYS"         envDefault:"7"`
	BackupS3Region                string `env:"BACKUP_S3_REGION"                   envDefault:""`
	BackupS3Bucket                string `env:"BACKUP_S3_BUCKET"                   envDefault:""`
	BackupS3Prefix                string `env:"BACKUP_S3_PREFIX"                   envDefault:"backups/"`
	BackupS3Endpoint              string `env:"BACKUP_S3_ENDPOINT"                 envDefault:""`
	BackupS3URLStyle              string `env:"BACKUP_S3_URL_STYLE"                envDefault:"path"`
	BackupS3AccessKeyID           string `env:"BACKUP_S3_ACCESS_KEY_ID"            envDefault:""`
	BackupS3SecretAccessKey       string `env:"BACKUP_S3_SECRET_ACCESS_KEY"        envDefault:""`
	MigrationsDir                 string `env:"MIGRATIONS_DIR"                     envDefault:""`
	SeedDataDir                   string `env:"SEED_DATA_DIR"                      envDefault:"db/seed/data"`
	APIDocsEnabled                bool   `env:"API_DOCS_ENABLED"                   envDefault:"false"`
	TenantToggleablePlugins       string `env:"TENANT_TOGGLEABLE_PLUGINS"          envDefault:""`
}

func parseConfigFromEnv() (Config, error) {
	var raw configRaw
	if err := env.Parse(&raw); err != nil {
		return Config{}, fmt.Errorf("env parse: %w", err)
	}
	cfg := raw.asConfig()
	key, err := parseEncryptionKey(raw.EncryptionKey)
	if err != nil {
		return Config{}, err
	}
	cfg.EncryptionKey = key
	return cfg, nil
}

// parseEncryptionKey decodes APP_ENCRYPTION_KEY: 32 random bytes as 64 hex
// characters (openssl rand -hex 32). Every environment requires it.
func parseEncryptionKey(raw string) ([]byte, error) {
	if raw == "" {
		return nil, fmt.Errorf("APP_ENCRYPTION_KEY is required (generate with: openssl rand -hex 32)")
	}
	key, err := hex.DecodeString(raw)
	if err != nil || len(key) != secretbox.KeySize {
		return nil, fmt.Errorf("APP_ENCRYPTION_KEY must be %d bytes as %d hex characters (openssl rand -hex 32)", secretbox.KeySize, 2*secretbox.KeySize)
	}
	return key, nil
}

func (raw *configRaw) asConfig() Config {
	return Config{
		AppEnv:                  Env(raw.AppEnv),
		AppName:                 raw.AppName,
		AppBaseDomain:           raw.AppBaseDomain,
		MaxOwnedWorkspaces:      raw.MaxOwnedWorkspaces,
		HTTPPort:                raw.HTTPPort,
		MTLSEnabled:             raw.MTLSEnabled,
		MTLSCertFile:            raw.MTLSCertFile,
		MTLSKeyFile:             raw.MTLSKeyFile,
		MTLSClientCAFile:        raw.MTLSClientCAFile,
		SPIFFETrustDomain:       raw.SPIFFETrustDomain,
		ShutdownTimeout:         time.Duration(raw.ShutdownTimeoutSeconds) * time.Second,
		ShutdownReadinessDelay:  time.Duration(raw.ShutdownReadinessDelaySeconds) * time.Second,
		LogLevel:                raw.LogLevel,
		MigrationsDir:           raw.MigrationsDir,
		SeedDataDir:             raw.SeedDataDir,
		APIDocsEnabled:          raw.APIDocsEnabled,
		TenantToggleablePlugins: ParseCSV(raw.TenantToggleablePlugins),

		DatabaseURL:          raw.DatabaseURL,
		DatabaseReadURL:      raw.DatabaseReadURL,
		OwnerDatabaseURL:     raw.OwnerDatabaseURL,
		DatabaseJobsMaxConns: raw.DatabaseJobsMaxConns,
		RLSBypassDatabaseURL: raw.RLSBypassDatabaseURL,
		RLSBypassDBMaxConns:  raw.RLSBypassDBMaxConns,
		DBMaxConns:           raw.DBMaxConns,
		DBMinConns:           raw.DBMinConns,
		DBMaxConnLifetime:    time.Duration(raw.DBMaxConnLifetimeMinutes) * time.Minute,
		DBMaxConnIdleTime:    time.Duration(raw.DBMaxConnIdleMinutes) * time.Minute,
		DBConnectTimeout:     time.Duration(raw.DBConnectTimeoutSeconds) * time.Second,
		DBHealthCheckPeriod:  time.Duration(raw.DBHealthCheckPeriodSeconds) * time.Second,
		DBStatementTimeoutMs: raw.DBStatementTimeoutMs,
		DBSSLMode:            raw.DBSSLMode,
		DBSSLCert:            raw.DBSSLCert,
		DBSSLKey:             raw.DBSSLKey,
		DBSSLRootCert:        raw.DBSSLRootCert,

		RedisURL:      raw.RedisURL,
		RedisRequired: raw.RedisRequired,

		CORSOrigins:           maybeAppendTenantWildcardCORS(ParseCSV(raw.CORSOrigins), raw.AppBaseDomain),
		JWTSecret:             raw.JWTSecret,
		JWTPrivateKey:         raw.JWTPrivateKey,
		JWTPublicKey:          raw.JWTPublicKey,
		JWTPrivateKeyPrevious: raw.JWTPrivateKeyPrevious,
		JWTPublicKeyPrevious:  raw.JWTPublicKeyPrevious,
		JWTSecretPrevious:     raw.JWTSecretPrevious,
		FilesSigningKey:       raw.FilesSigningKey,
		JWTKeyID:              raw.JWTKeyID,
		JWTKeyIDPrevious:      raw.JWTKeyIDPrevious,
		JWTExpiryHours:        raw.JWTExpiryHours,
		FunctionRateLimitRPM:  parseKeyValueIntMap(raw.FunctionRateLimitRPM),

		RateLimitPerMin:       raw.RateLimitPerMin,
		APIKeyRateLimitPerMin: raw.APIKeyRateLimitPerMin,
		LoginRateLimit:        raw.LoginRateLimit,
		MaxLoginAttempts:      raw.MaxLoginAttempts,
		LoginLockoutWindow:    time.Duration(raw.LoginLockoutWindowMin) * time.Minute,
		LoginLockoutDuration:  time.Duration(raw.LoginLockoutDurationMin) * time.Minute,
		POSDeviceTTL:          time.Duration(raw.POSDeviceTTLDays) * 24 * time.Hour,
		POSSessionTTL:         time.Duration(raw.POSSessionTTLMinutes) * time.Minute,

		OTLPEndpoint:       raw.OTLPEndpoint,
		TraceSampleRatio:   raw.TraceSampleRatio,
		MetricsBearerToken: raw.MetricsBearerToken,

		SentryDSN:              raw.SentryDSN,
		SentryEnvironment:      raw.SentryEnvironment,
		SentryEnableLogs:       raw.SentryEnableLogs,
		SentryLogLevel:         strings.ToLower(raw.SentryLogLevel),
		SentryErrorSampleRate:  raw.SentryErrorSampleRate,
		SentryTracesSampleRate: raw.SentryTracesSampleRate,

		MaxBodySize:      raw.MaxBodySize,
		HTTPReadTimeout:  time.Duration(raw.HTTPReadTimeoutSec) * time.Second,
		HTTPWriteTimeout: time.Duration(raw.HTTPWriteTimeoutSec) * time.Second,
		HTTPIdleTimeout:  time.Duration(raw.HTTPIdleTimeoutSec) * time.Second,

		DebugLogBodies:           raw.DebugLogBodies,
		LogSuccessSampleEvery:    raw.LogSuccessSampleEvery,
		LogSlowRequestMs:         raw.LogSlowRequestMs,
		LogSuppressHealthMetrics: raw.LogSuppressHealthMetrics,
		LogErrorBurstEvery:       raw.LogErrorBurstEvery,
		LogFilePath:              raw.LogFilePath,
		LogFileLevel:             raw.LogFileLevel,
		LogConsoleMode:           raw.LogConsoleMode,
		DBSlowQueryMs:            raw.DBSlowQueryMs,
		DBSlowQueryWarnMs:        raw.DBSlowQueryWarnMs,
		DBQueryLogSampleEvery:    raw.DBQueryLogSampleEvery,
		TrackSessionMinUpdateSec: raw.TrackSessionMinUpdateSec,

		HTTPSRedirect:                 raw.HTTPSRedirect,
		HTTPTrustedProxyCount:         raw.HTTPTrustedProxyCount,
		LogHTTPClientMetadata:         raw.LogHTTPClientMetadata,
		LogTraceparentHeader:          raw.LogTraceparentHeader,
		LogDBPoolStatsOnSlow:          raw.LogDBPoolStatsOnSlow,
		LogRateLimitRejectSampleEvery: raw.LogRateLimitRejectSampleEvery,
		LogDevConsoleShrink:           raw.LogDevConsoleShrink,

		FileUploadDir:     raw.FileUploadDir,
		FileUploadMaxMB:   raw.FileUploadMaxMB,
		AttachmentMaxMB:   raw.AttachmentMaxMB,
		StorageProvider:   raw.StorageProvider,
		S3Region:          raw.S3Region,
		S3Bucket:          raw.S3Bucket,
		S3Prefix:          raw.S3Prefix,
		S3Endpoint:        raw.S3Endpoint,
		S3URLStyle:        raw.S3URLStyle,
		S3AccessKeyID:     raw.S3AccessKeyID,
		S3SecretAccessKey: raw.S3SecretAccessKey,

		AppBaseURL:   raw.AppBaseURL,
		SMTPHost:     raw.SMTPHost,
		SMTPPort:     raw.SMTPPort,
		SMTPUser:     raw.SMTPUser,
		SMTPPass:     raw.SMTPPass,
		SMTPFrom:     raw.SMTPFrom,
		ResendAPIKey: raw.ResendAPIKey,

		WorkspaceMailDailyLimit: raw.WorkspaceMailDailyLimit,
		MailReservedSenderNames: reservedSenderNames(raw.MailReservedSenderNames),

		ErrorTypeBaseURL: raw.ErrorTypeBaseURL,

		OpenAIAPIKey:           raw.OpenAIAPIKey,
		OpenAIModel:            raw.OpenAIModel,
		GeminiAPIKey:           raw.GeminiAPIKey,
		GeminiModel:            raw.GeminiModel,
		AnthropicAPIKey:        raw.AnthropicAPIKey,
		AnthropicModel:         raw.AnthropicModel,
		AIProvider:             strings.ToLower(strings.TrimSpace(raw.AIProvider)),
		TwilioAccountSID:       raw.TwilioAccountSID,
		TwilioAuthToken:        raw.TwilioAuthToken,
		TwilioFromNumber:       raw.TwilioFromNumber,
		TurnstileSiteKey:       raw.TurnstileSiteKey,
		TurnstileSecret:        raw.TurnstileSecret,
		StripeWebhookSecret:    raw.StripeWebhookSecret,
		StripeSecretKey:        raw.StripeSecretKey,
		OIDCIssuer:             strings.TrimSpace(raw.OIDCIssuer),
		OIDCClientID:           strings.TrimSpace(raw.OIDCClientID),
		OIDCClientSecret:       raw.OIDCClientSecret,
		OIDCProviderLabel:      strings.TrimSpace(raw.OIDCProviderLabel),
		OIDCTrustProviderEmail: raw.OIDCTrustProviderEmail,

		TavilyAPIKey:          raw.TavilyAPIKey,
		DiscordBotToken:       raw.DiscordBotToken,
		TelegramBotToken:      raw.TelegramBotToken,
		SlackBotToken:         raw.SlackBotToken,
		WhatsAppAccessToken:   raw.WhatsAppAccessToken,
		WhatsAppPhoneNumberID: raw.WhatsAppPhoneNumberID,

		ScheduledReportsEnabled:    raw.ScheduledReportsEnabled,
		ScheduledReportsInterval:   time.Duration(raw.ScheduledReportsIntervalHrs) * time.Hour,
		ScheduledReportsReportType: raw.ScheduledReportsReportType,
		ScheduledReportsRecipients: raw.ScheduledReportsRecipients,
		ScheduledReportsTenantID:   raw.ScheduledReportsTenantID,
		ScheduledReportsCompanyID:  raw.ScheduledReportsCompanyID,

		DefaultTimeoutSeconds:  raw.DefaultTimeoutSeconds,
		CRUDTimeoutSeconds:     raw.CRUDTimeoutSeconds,
		ExportTimeoutSeconds:   raw.ExportTimeoutSeconds,
		FunctionTimeoutSeconds: raw.FunctionTimeoutSeconds,
		AITimeoutSeconds:       raw.AITimeoutSeconds,

		ExportMaxRows: raw.ExportMaxRows,

		AuditWorkers:   raw.AuditWorkers,
		AuditQueueSize: raw.AuditQueueSize,

		OutboxPollIntervalMs: raw.OutboxPollIntervalMs,
		OutboxBatchSize:      raw.OutboxBatchSize,
		OutboxRetentionHours: raw.OutboxRetentionHours,

		AuditRetentionDays:      raw.AuditRetentionDays,
		FileRetentionDays:       raw.FileRetentionDays,
		SoftDeleteRetentionDays: raw.SoftDeleteRetentionDays,
		BackupDir:               raw.BackupDir,
		BackupRetentionDays:     raw.BackupRetentionDays,
		ArchivalEnabled:         raw.ArchivalEnabled,
		ArchivalInterval:        time.Duration(raw.ArchivalIntervalHours) * time.Hour,
		ArchivalRetentionDays:   raw.ArchivalRetentionDays,
		ArchivalTables:          raw.ArchivalTables,

		WorkspaceErasureEnabled:    raw.WorkspaceErasureEnabled,
		WorkspaceDeletionGraceDays: raw.WorkspaceDeletionGraceDays,
		WorkspaceExportKeepDays:    raw.WorkspaceExportKeepDays,

		BackupS3Region:          raw.BackupS3Region,
		BackupS3Bucket:          raw.BackupS3Bucket,
		BackupS3Prefix:          raw.BackupS3Prefix,
		BackupS3Endpoint:        raw.BackupS3Endpoint,
		BackupS3URLStyle:        raw.BackupS3URLStyle,
		BackupS3AccessKeyID:     raw.BackupS3AccessKeyID,
		BackupS3SecretAccessKey: raw.BackupS3SecretAccessKey,
	}
}
