package config

import (
	"io/fs"
	"os"
	"strings"
	"time"
)

// Config holds all runtime configuration for the application, sourced from
// environment variables with sensible defaults for local development.
// Use [Load] to construct a validated Config instance.
//
// Fields are grouped by concern. New code can also use the typed accessor
// methods (e.g. [Config.DB], [Config.Auth]) for grouped access.
type Config struct {
	// --- App ---
	AppEnv             Env
	AppName            string
	AppBaseDomain      string
	MaxOwnedWorkspaces int
	HTTPPort           string
	MTLSEnabled        bool
	MTLSCertFile       string
	MTLSKeyFile        string
	MTLSClientCAFile   string
	SPIFFETrustDomain  string
	ShutdownTimeout    time.Duration
	// ShutdownReadinessDelay is how long /readyz fails before the HTTP drain.
	ShutdownReadinessDelay time.Duration
	LogLevel               string
	// MigrationsDir is MIGRATIONS_DIR: the linear-pad migration tree
	// (backend/db/migrations). Empty means it is looked for from the working directory.
	MigrationsDir string
	// Migrations is the tree a host embeds (Linear Pad's backend/db
	// migrations); it wins over MigrationsDir.
	Migrations     fs.FS
	SeedDataDir    string
	EmbeddedMode   bool // true when running embedded inside Linear Pad (LoadEmbedded)
	APIDocsEnabled bool // serve Scalar UI at GET /docs and GET /openapi.json when API_DOCS_ENABLED=true
	// TenantToggleablePlugins (TENANT_TOGGLEABLE_PLUGINS, comma-separated) lists
	// the optional plugin IDs a tenant administrator may enable. Empty (the
	// default) means none, so phase-2 modules stay off for shop tenants; "*"
	// allows every optional plugin (full ERP). Platform admins are not limited.
	TenantToggleablePlugins []string

	// --- Database ---
	DatabaseURL     string
	DatabaseReadURL string // optional read replica DSN; empty falls back to DatabaseURL
	// OwnerDatabaseURL is the schema owner's DSN, used by migrations, seeding
	// and backups (pg_dump). The server's DATABASE_URL role must not bypass
	// row-level security, so it cannot own the schema or dump it; empty means
	// DATABASE_URL is used (local development).
	OwnerDatabaseURL string
	// RLSBypassDatabaseURL (RLS_BYPASS_DATABASE_URL) connects as a LOGIN
	// NOSUPERUSER BYPASSRLS role granted DML only. Cross-tenant work (platform
	// jobs, tenant-less platform operators) runs on its pool: tenant_isolation
	// honours no session setting, so the tenant pool's role cannot leave its
	// tenant whatever SQL it runs. Required outside local environments.
	RLSBypassDatabaseURL string
	RLSBypassDBMaxConns  int32
	DatabaseJobsMaxConns int32
	DBMaxConns           int32
	DBMinConns           int32
	DBMaxConnLifetime    time.Duration
	DBMaxConnIdleTime    time.Duration
	DBConnectTimeout     time.Duration // per-connection dial+handshake timeout
	DBHealthCheckPeriod  time.Duration // how often idle connections are verified; 0 = pgx default (1m)
	DBStatementTimeoutMs int           // server-side statement_timeout in ms (DB_STATEMENT_TIMEOUT_MS, default 30000)
	DBSSLMode            string
	DBSSLCert            string
	DBSSLKey             string
	DBSSLRootCert        string

	// --- Redis ---
	RedisURL      string
	RedisRequired bool

	// --- Auth ---
	// EncryptionKey (APP_ENCRYPTION_KEY) is the 32-byte root of every
	// at-rest secret key and non-JWT signing key; see package secretbox.
	EncryptionKey []byte
	// EncryptionKeysPrevious (APP_ENCRYPTION_KEY_PREVIOUS) are the keys that
	// still open what EncryptionKey did not seal, while the key is replaced.
	EncryptionKeysPrevious [][]byte
	CORSOrigins            []string
	JWTSecret              string
	JWTPrivateKey          string
	JWTPublicKey           string
	JWTPrivateKeyPrevious  string
	JWTPublicKeyPrevious   string
	JWTSecretPrevious      string // optional; when set with JWTKeyID*, enables HS256 key rotation
	FilesSigningKey        string // optional; signs public file URLs (falls back to JWT_SECRET)
	JWTKeyID               string // kid for JWT_SECRET (new tokens)
	JWTKeyIDPrevious       string // kid for JWT_SECRET_PREVIOUS
	JWTExpiryHours         int
	FunctionRateLimitRPM   map[string]int // optional per-function /functions/{fn} overrides (req/min)

	// --- Rate limiting ---
	RateLimitPerMin int
	// APIKeyRateLimitPerMin is each API key's own requests-per-minute budget.
	APIKeyRateLimitPerMin int
	LoginRateLimit        int
	MaxLoginAttempts      int
	LoginLockoutWindow    time.Duration
	LoginLockoutDuration  time.Duration
	// POSDeviceTTL is how long a paired POS terminal's device token (and its
	// cached device record) stays valid.
	POSDeviceTTL time.Duration
	// POSSessionTTL is how long a till's cashier sign-in token lives. The
	// terminal refreshes it while the cashier is active at an unlocked till.
	POSSessionTTL time.Duration

	// --- Observability ---
	OTLPEndpoint     string
	TraceSampleRatio float64
	// MetricsBearerToken authorizes remote scrapes of /metrics and other ops
	// endpoints. Loopback is always allowed; empty means loopback-only.
	MetricsBearerToken string

	// Sentry (optional; empty SENTRY_DSN keeps the in-process logger-only path).
	SentryDSN              string
	SentryEnvironment      string  // optional override; defaults to APP_ENV
	SentryEnableLogs       bool    // forwards sanitized structured logs to Sentry Logs
	SentryLogLevel         string  // minimum level forwarded to Sentry Logs
	SentryErrorSampleRate  float64 // error-event sample rate; must be in [0,1]
	SentryTracesSampleRate float64 // request-trace sample rate; must be in [0,1]

	// --- HTTP ---
	MaxBodySize      int64
	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration

	// --- Logging ---
	DebugLogBodies           bool
	LogSuccessSampleEvery    int
	LogSlowRequestMs         int
	LogSuppressHealthMetrics bool
	LogErrorBurstEvery       int
	LogFilePath              string
	LogFileLevel             string
	LogConsoleMode           string
	DBSlowQueryMs            int
	DBSlowQueryWarnMs        int
	DBQueryLogSampleEvery    int
	TrackSessionMinUpdateSec int

	// HTTP / log enrichment (optional; safe defaults preserve prior behavior).
	// HTTPSRedirect is "auto" (redirect outside development), "on", or "off".
	// Deployments with no TLS terminator in front must use "off": redirecting
	// to a scheme nothing serves breaks every API call.
	HTTPSRedirect                 string
	HTTPTrustedProxyCount         int
	LogHTTPClientMetadata         bool
	LogTraceparentHeader          bool
	LogDBPoolStatsOnSlow          bool
	LogRateLimitRejectSampleEvery int
	LogDevConsoleShrink           bool

	// --- Storage ---
	FileUploadDir   string
	FileUploadMaxMB int64
	// AttachmentMaxMB bounds one file kept with a record.
	AttachmentMaxMB   int64
	StorageProvider   string
	S3Region          string
	S3Bucket          string
	S3Prefix          string
	S3Endpoint        string
	S3URLStyle        string
	S3AccessKeyID     string
	S3SecretAccessKey string

	// --- Email ---
	AppBaseURL   string
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPass     string
	SMTPFrom     string
	ResendAPIKey string

	// WorkspaceMailDailyLimit is how many mails a workspace may send in a day
	// from the installation's address; 0 is no limit.
	WorkspaceMailDailyLimit int
	// MailReservedSenderNames are names a workspace may not send under from it.
	MailReservedSenderNames []string

	// ErrorTypeBaseURL prefixes the RFC 7807 problem `type` URI of API errors.
	ErrorTypeBaseURL string

	// --- Integrations ---
	OpenAIAPIKey    string
	OpenAIModel     string
	GeminiAPIKey    string
	GeminiModel     string
	AnthropicAPIKey string
	AnthropicModel  string
	// AIProvider names the LLM backend AI calls run on by default: anthropic,
	// gemini or openai. Empty picks by which key is set (see the ai module).
	AIProvider            string
	TavilyAPIKey          string
	DiscordBotToken       string
	TelegramBotToken      string
	SlackBotToken         string
	WhatsAppAccessToken   string
	WhatsAppPhoneNumberID string
	TwilioAccountSID      string
	TwilioAuthToken       string
	TwilioFromNumber      string
	// Cloudflare Turnstile: both set enables the CAPTCHA on login and signup.
	TurnstileSiteKey    string
	TurnstileSecret     string
	StripeWebhookSecret string
	StripeSecretKey     string

	// OIDC (optional SSO sidecar — identity only; ERP RBAC unchanged).
	OIDCIssuer        string
	OIDCClientID      string
	OIDCClientSecret  string
	OIDCProviderLabel string
	// OIDCTrustProviderEmail opts the platform IdP into email linking without
	// an email_verified claim (Entra ID / Azure AD). Default false.
	OIDCTrustProviderEmail bool

	// --- Scheduled reports ---
	ScheduledReportsEnabled    bool
	ScheduledReportsInterval   time.Duration
	ScheduledReportsReportType string
	ScheduledReportsRecipients string
	ScheduledReportsTenantID   string
	ScheduledReportsCompanyID  string

	// --- Timeouts ---
	DefaultTimeoutSeconds  int
	CRUDTimeoutSeconds     int
	ExportTimeoutSeconds   int
	FunctionTimeoutSeconds int
	AITimeoutSeconds       int

	// --- Export ---
	ExportMaxRows int64

	// --- Audit worker pool ---
	AuditWorkers   int
	AuditQueueSize int

	// --- Event outbox poller ---
	OutboxPollIntervalMs int
	OutboxBatchSize      int
	OutboxRetentionHours int

	// --- Retention & backup ---
	AuditRetentionDays      int
	FileRetentionDays       int
	SoftDeleteRetentionDays int
	BackupDir               string
	BackupRetentionDays     int
	// BackupMaxAge is how old the newest good backup may be before the app warns.
	BackupMaxAge time.Duration
	// SingleUnit is a server that is one shop's own install (SINGLE_UNIT).
	SingleUnit            bool
	ArchivalEnabled       bool
	ArchivalInterval      time.Duration
	ArchivalRetentionDays int
	ArchivalTables        string

	// JobsOnHold are the nightly jobs that do not start by themselves.
	JobsOnHold []string

	// --- Workspace copies and deleted workspaces ---
	WorkspaceErasureEnabled    bool
	WorkspaceDeletionGraceDays int
	WorkspaceExportKeepDays    int

	// --- Backup off-site upload (optional) ---
	BackupS3Region          string
	BackupS3Bucket          string
	BackupS3Prefix          string
	BackupS3Endpoint        string
	BackupS3URLStyle        string
	BackupS3AccessKeyID     string
	BackupS3SecretAccessKey string
}

// Load reads configuration from environment variables (github.com/caarlos0/env/v11).
// Any malformed value fails the load: there is no permissive fallback, so a
// typo in a numeric or boolean variable can never silently become a default.
// It then resolves the DSN, applies SSL URL tweaks and validates.
func Load() (Config, error) {
	// Load .secrets.yaml (if present) as env-var defaults before any parsing.
	// Environment variables always take precedence over YAML values.
	loadSecretsYAML()

	cfg, err := parseConfigFromEnv()
	if err != nil {
		return Config{}, err
	}

	resolvedDB, err := resolveDatabaseURLFromEnv(cfg.DatabaseURL)
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseURL = resolvedDB
	cfg.DatabaseURL = cfg.applyDBSSL()
	cfg.HTTPPort = ResolveListenPort()
	if cfg.AppEnv.IsProductionLike() {
		// Auth revocation and idempotency depend on Redis; production never
		// degrades to the in-process fallback when it is unreachable at boot.
		cfg.RedisRequired = true
	}
	if cfg.DebugLogBodies && !cfg.AppEnv.IsProductionLike() && os.Getenv("DEBUG_LOG_BODIES_CONFIRM") != "1" {
		cfg.DebugLogBodies = false
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	applyDevelopmentDefaultRateLimits(&cfg)

	return cfg, nil
}

// applyDBSSL appends sslmode and certificate paths to DatabaseURL when
// DB_SSL_MODE is set and sslmode is not already present in the URL.
func (c Config) applyDBSSL() string {
	url := c.DatabaseURL
	if c.DBSSLMode == "" {
		return url
	}
	if strings.Contains(url, "sslmode=") {
		return url
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	url += sep + "sslmode=" + c.DBSSLMode
	if c.DBSSLCert != "" {
		url += "&sslcert=" + c.DBSSLCert
	}
	if c.DBSSLKey != "" {
		url += "&sslkey=" + c.DBSSLKey
	}
	if c.DBSSLRootCert != "" {
		url += "&sslrootcert=" + c.DBSSLRootCert
	}
	return url
}
