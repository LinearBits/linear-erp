package config

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// MinWorkspaceGraceDays is the shortest time a deleted workspace is kept. The
// database holds the same floor (workspace_deletions_grace_check).
const MinWorkspaceGraceDays = 7

func logConfigValidateErr(event, step string, err error) error {
	ctx := logging.RootContext("config", "validate")
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "config.validate"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
	)
	return err
}

func (c *Config) validate() error {
	for _, validator := range orderedConfigValidators() {
		if err := validator(c); err != nil {
			return logConfigValidateErr("config.validate.failed", "validator", err)
		}
	}
	return nil
}

func (c Config) validateCommonConstraints() error {
	// Table-driven positive-int checks.
	positiveInts := []struct {
		name string
		val  int
	}{
		{"DB_SLOW_QUERY_MS", c.DBSlowQueryMs},
		{"DB_SLOW_QUERY_WARN_MS", c.DBSlowQueryWarnMs},
		{"DB_QUERY_LOG_SAMPLE_EVERY", c.DBQueryLogSampleEvery},
		{"DEFAULT_TIMEOUT_SECONDS", c.DefaultTimeoutSeconds},
		{"CRUD_TIMEOUT_SECONDS", c.CRUDTimeoutSeconds},
		{"EXPORT_TIMEOUT_SECONDS", c.ExportTimeoutSeconds},
		{"FUNCTION_TIMEOUT_SECONDS", c.FunctionTimeoutSeconds},
		{"AI_TIMEOUT_SECONDS", c.AITimeoutSeconds},
		{"DB_STATEMENT_TIMEOUT_MS", c.DBStatementTimeoutMs},
		{"LOG_SLOW_REQUEST_MS", c.LogSlowRequestMs},
		{"DATABASE_JOBS_MAX_CONNS", int(c.DatabaseJobsMaxConns)},
		{"RLS_BYPASS_DB_MAX_CONNS", int(c.RLSBypassDBMaxConns)},
		{"AUDIT_WORKERS", c.AuditWorkers},
		{"AUDIT_QUEUE_SIZE", c.AuditQueueSize},
		{"OUTBOX_POLL_INTERVAL_MS", c.OutboxPollIntervalMs},
		{"OUTBOX_BATCH_SIZE", c.OutboxBatchSize},
		{"OUTBOX_RETENTION_HOURS", c.OutboxRetentionHours},
		{"WORKSPACE_EXPORT_KEEP_DAYS", c.WorkspaceExportKeepDays},
	}
	for _, check := range positiveInts {
		if check.val <= 0 {
			return fmt.Errorf("%s must be positive, got %d", check.name, check.val)
		}
	}

	if c.WorkspaceDeletionGraceDays < MinWorkspaceGraceDays || c.WorkspaceDeletionGraceDays > 365 {
		return fmt.Errorf("WORKSPACE_DELETION_GRACE_DAYS must be between %d and 365, got %d", MinWorkspaceGraceDays, c.WorkspaceDeletionGraceDays)
	}

	// Table-driven non-negative-int checks.
	nonNegativeInts := []struct {
		name string
		val  int
	}{
		{"RATE_LIMIT_PER_MIN", c.RateLimitPerMin},
		{"LOGIN_RATE_LIMIT_PER_MIN", c.LoginRateLimit},
		{"MAX_LOGIN_ATTEMPTS", c.MaxLoginAttempts},
		{"TRACK_SESSION_MIN_UPDATE_SEC", c.TrackSessionMinUpdateSec},
		{"AUDIT_RETENTION_DAYS", c.AuditRetentionDays},
		{"FILE_RETENTION_DAYS", c.FileRetentionDays},
		{"SOFT_DELETE_RETENTION_DAYS", c.SoftDeleteRetentionDays},
		{"BACKUP_RETENTION_DAYS", c.BackupRetentionDays},
		{"WORKSPACE_MAIL_DAILY_LIMIT", c.WorkspaceMailDailyLimit},
	}
	for _, check := range nonNegativeInts {
		if check.val < 0 {
			return fmt.Errorf("%s must be non-negative, got %d", check.name, check.val)
		}
	}

	// Table-driven positive-duration checks.
	positiveDurations := []struct {
		name string
		val  time.Duration
	}{
		{"HTTP_READ_TIMEOUT", c.HTTPReadTimeout},
		{"HTTP_WRITE_TIMEOUT", c.HTTPWriteTimeout},
		{"HTTP_IDLE_TIMEOUT", c.HTTPIdleTimeout},
		{"SHUTDOWN_TIMEOUT_SECONDS", c.ShutdownTimeout},
		{"DB_MAX_CONN_LIFETIME_MINUTES", c.DBMaxConnLifetime},
		{"DB_MAX_CONN_IDLE_TIME_MINUTES", c.DBMaxConnIdleTime},
		{"DB_CONNECT_TIMEOUT_SECONDS", c.DBConnectTimeout},
		{"POS_DEVICE_TTL_DAYS", c.POSDeviceTTL},
		{"POS_SESSION_TTL_MINUTES", c.POSSessionTTL},
		{"BACKUP_MAX_AGE_HOURS", c.BackupMaxAge},
	}
	for _, check := range positiveDurations {
		if check.val <= 0 {
			return fmt.Errorf("%s must be positive", check.name)
		}
	}

	// Table-driven ratio [0,1] checks.
	ratios := []struct {
		name string
		val  float64
	}{
		{"TRACE_SAMPLE_RATIO", c.TraceSampleRatio},
		{"SENTRY_ERROR_SAMPLE_RATE", c.SentryErrorSampleRate},
		{"SENTRY_TRACES_SAMPLE_RATE", c.SentryTracesSampleRate},
	}
	for _, check := range ratios {
		if check.val < 0 || check.val > 1 {
			return fmt.Errorf("%s must be between 0 and 1", check.name)
		}
	}

	if err := c.validateRequestTimeoutBudgets(); err != nil {
		return err
	}

	if c.MaxBodySize <= 0 {
		return fmt.Errorf("MAX_BODY_SIZE_BYTES must be positive")
	}
	if c.DBSlowQueryWarnMs < c.DBSlowQueryMs {
		return fmt.Errorf("DB_SLOW_QUERY_WARN_MS must be greater than or equal to DB_SLOW_QUERY_MS")
	}

	port, err := strconv.Atoi(c.HTTPPort)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("HTTP_PORT must be a valid port number (1-65535), got %q", c.HTTPPort)
	}

	if c.DBMaxConns < 1 {
		return fmt.Errorf("DB_MAX_CONNS must be at least 1, got %d", c.DBMaxConns)
	}
	if c.DBMinConns < 0 {
		return fmt.Errorf("DB_MIN_CONNS must be non-negative, got %d", c.DBMinConns)
	}
	if c.DBMinConns > c.DBMaxConns {
		return fmt.Errorf("DB_MIN_CONNS (%d) must not exceed DB_MAX_CONNS (%d)", c.DBMinConns, c.DBMaxConns)
	}

	if c.FileUploadMaxMB <= 0 {
		return fmt.Errorf("FILE_UPLOAD_MAX_MB must be positive, got %d", c.FileUploadMaxMB)
	}
	if c.AttachmentMaxMB <= 0 {
		return fmt.Errorf("ATTACHMENT_MAX_MB must be positive, got %d", c.AttachmentMaxMB)
	}
	if c.ExportMaxRows < 0 {
		return fmt.Errorf("EXPORT_MAX_ROWS must be non-negative (0 = unlimited), got %d", c.ExportMaxRows)
	}
	if c.LogSuccessSampleEvery < 1 {
		return fmt.Errorf("LOG_SUCCESS_SAMPLE_EVERY must be at least 1, got %d", c.LogSuccessSampleEvery)
	}
	if c.LogErrorBurstEvery < 1 {
		return fmt.Errorf("LOG_ERROR_BURST_EVERY must be at least 1, got %d", c.LogErrorBurstEvery)
	}
	if err := validateLogConsoleMode(c.LogConsoleMode); err != nil {
		return err
	}
	if err := validateLogLevelEnv("LOG_FILE_LEVEL", c.LogFileLevel); err != nil {
		return err
	}
	if err := validateLogLevelEnv("SENTRY_LOG_LEVEL", c.SentryLogLevel); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(c.HTTPSRedirect)) {
	case "", "auto", "on", "true", "1", "yes", "off", "false", "0", "no":
	default:
		return fmt.Errorf("HTTPS_REDIRECT must be auto, on, or off, got %q", c.HTTPSRedirect)
	}
	if c.HTTPTrustedProxyCount < 0 {
		return fmt.Errorf("HTTP_TRUSTED_PROXY_COUNT must be non-negative, got %d", c.HTTPTrustedProxyCount)
	}
	if c.LogRateLimitRejectSampleEvery < 1 {
		return fmt.Errorf(
			"LOG_RATE_LIMIT_REJECT_SAMPLE_EVERY must be at least 1, got %d",
			c.LogRateLimitRejectSampleEvery,
		)
	}

	if strings.TrimSpace(c.StorageProvider) == "s3" {
		for _, req := range []struct{ name, val string }{
			{"S3_REGION", c.S3Region},
			{"S3_ACCESS_KEY_ID", c.S3AccessKeyID},
			{"S3_SECRET_ACCESS_KEY", c.S3SecretAccessKey},
		} {
			if strings.TrimSpace(req.val) == "" {
				return fmt.Errorf("%s is required when STORAGE_PROVIDER is s3", req.name)
			}
		}
	}

	if strings.TrimSpace(c.SMTPHost) != "" {
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			return fmt.Errorf("SMTP_PORT must be a valid port (1-65535) when SMTP_HOST is set, got %d", c.SMTPPort)
		}
		if strings.TrimSpace(c.SMTPFrom) == "" {
			return fmt.Errorf("SMTP_FROM is required when SMTP_HOST is set")
		}
	}

	if c.JWTExpiryHours > 8760 {
		return fmt.Errorf("JWT_EXPIRY_HOURS is unreasonably large (%d > 8760 = 1 year)", c.JWTExpiryHours)
	}

	return nil
}

// validateRequestTimeoutBudgets keeps the per-route handler budgets inside the
// outer request timeout (DEFAULT_TIMEOUT_SECONDS, applied to every request) and
// the outer timeout inside the server write deadline. A route budget above the
// outer cap is silently cut short by it, and a write deadline at or below the cap
// drops the connection before the 504 can be written.
func (c Config) validateRequestTimeoutBudgets() error {
	for _, budget := range []struct {
		name string
		sec  int
	}{
		{"CRUD_TIMEOUT_SECONDS", c.CRUDTimeoutSeconds},
		{"EXPORT_TIMEOUT_SECONDS", c.ExportTimeoutSeconds},
		{"FUNCTION_TIMEOUT_SECONDS", c.FunctionTimeoutSeconds},
		{"AI_TIMEOUT_SECONDS", c.AITimeoutSeconds},
	} {
		if budget.sec > c.DefaultTimeoutSeconds {
			return fmt.Errorf(
				"%s (%d) must not exceed DEFAULT_TIMEOUT_SECONDS (%d), the outer request timeout",
				budget.name, budget.sec, c.DefaultTimeoutSeconds,
			)
		}
	}
	if c.HTTPWriteTimeout <= time.Duration(c.DefaultTimeoutSeconds)*time.Second {
		return fmt.Errorf(
			"HTTP_WRITE_TIMEOUT (%s) must be greater than DEFAULT_TIMEOUT_SECONDS (%ds)",
			c.HTTPWriteTimeout, c.DefaultTimeoutSeconds,
		)
	}
	return nil
}

// RequestTimeout is the outer per-request handler deadline (DEFAULT_TIMEOUT_SECONDS).
func (c Config) RequestTimeout() time.Duration {
	return time.Duration(c.DefaultTimeoutSeconds) * time.Second
}

// ExtractSSLMode returns the sslmode query parameter from a Postgres DSN, or "" when absent.
func ExtractSSLMode(dbURL string) string {
	lower := strings.ToLower(dbURL)
	idx := strings.Index(lower, "sslmode=")
	if idx < 0 {
		return ""
	}
	rest := lower[idx+len("sslmode="):]
	if end := strings.IndexAny(rest, "& \t"); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func validateMTLSConfig(c *Config) error {
	if !c.MTLSEnabled {
		return nil
	}
	if strings.TrimSpace(c.MTLSClientCAFile) == "" {
		return fmt.Errorf("MTLS_ENABLED requires MTLS_CLIENT_CA_FILE in production or staging")
	}
	if strings.TrimSpace(c.MTLSCertFile) == "" || strings.TrimSpace(c.MTLSKeyFile) == "" {
		return fmt.Errorf("MTLS_ENABLED requires MTLS_CERT_FILE and MTLS_KEY_FILE in production or staging")
	}
	return nil
}

func validateProductionDBSSL(c *Config) error {
	if err := requireSecureSSLMode("DATABASE_URL", c.applyDBSSL()); err != nil {
		return err
	}
	if strings.TrimSpace(c.OwnerDatabaseURL) != "" {
		if err := requireSecureSSLMode("OWNER_DATABASE_URL", c.OwnerDatabaseURL); err != nil {
			return err
		}
	}
	if strings.TrimSpace(c.RLSBypassDatabaseURL) != "" {
		if err := requireSecureSSLMode("RLS_BYPASS_DATABASE_URL", c.RLSBypassDatabaseURL); err != nil {
			return err
		}
	}
	if strings.TrimSpace(c.DatabaseReadURL) == "" {
		return nil
	}
	return requireSecureSSLMode("DATABASE_READ_URL", c.DatabaseReadURL)
}

func requireSecureSSLMode(name, dsn string) error {
	switch mode := ExtractSSLMode(dsn); mode {
	case "require", "verify-full":
		return nil
	case "":
		return fmt.Errorf("%s must include sslmode=require or sslmode=verify-full in production or staging", name)
	default:
		return fmt.Errorf(
			"%s must use sslmode=require or sslmode=verify-full in production or staging (got %q)",
			name, mode,
		)
	}
}

func validateDevelopmentDBSSL(c *Config) error {
	mode := ExtractSSLMode(strings.ToLower(c.DatabaseURL))
	if mode != "disable" {
		return nil
	}
	if c.allowsInsecureDBSSL() {
		return nil
	}
	return fmt.Errorf(
		"DATABASE_URL must not use sslmode=disable when APP_ENV is %q (use sslmode=require or verify-full)",
		c.AppEnv,
	)
}

func (c Config) allowsInsecureDBSSL() bool {
	return c.AppEnv.IsLocal()
}
