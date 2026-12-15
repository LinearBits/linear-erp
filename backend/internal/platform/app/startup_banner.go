package app

import (
	"fmt"
	"log/slog"
	"strings"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// LogStartupBanner logs a structured summary of the active configuration at
// startup. Secrets are masked; only feature flags, pool sizes, and enabled
// integrations are shown.
func LogStartupBanner(cfg platformcfg.Config) {
	ctx := logging.RootContext("server", "startup")
	emit := func(event string, attrs ...slog.Attr) {
		logging.InfraEvent(ctx, slog.LevelInfo, event, attrs...)
	}

	emit("server.startup.banner", slog.String("marker", "start"))

	emit(
		"server.startup.environment",
		slog.String("app_env", string(cfg.AppEnv)),
		slog.String("app_name", cfg.AppName),
		slog.String("http_port", cfg.HTTPPort),
		slog.String("log_level", cfg.LogLevel),
	)

	emit(
		"server.startup.database",
		slog.String("database_url", maskDSN(cfg.DatabaseURL)),
		slog.Int64("max_conns", int64(cfg.DBMaxConns)),
		slog.Int64("min_conns", int64(cfg.DBMinConns)),
		slog.String("max_conn_lifetime", cfg.DBMaxConnLifetime.String()),
		slog.String("max_conn_idle_time", cfg.DBMaxConnIdleTime.String()),
		slog.String("ssl_mode", nonEmpty(cfg.DBSSLMode, "not set")),
	)

	emit(
		"server.startup.http_timeouts",
		slog.String("read_timeout", cfg.HTTPReadTimeout.String()),
		slog.String("write_timeout", cfg.HTTPWriteTimeout.String()),
		slog.String("idle_timeout", cfg.HTTPIdleTimeout.String()),
		slog.String("shutdown_timeout", cfg.ShutdownTimeout.String()),
		slog.Int("crud_timeout_s", cfg.CRUDTimeoutSeconds),
		slog.Int("export_timeout_s", cfg.ExportTimeoutSeconds),
		slog.Int("ai_timeout_s", cfg.AITimeoutSeconds),
	)

	emit(
		"server.startup.auth",
		slog.String("jwt_signing_key_redacted", maskSecret(cfg.JWTSecret)),
		slog.Int("jwt_expiry_hours", cfg.JWTExpiryHours),
		slog.Int("rate_limit_rps", cfg.RateLimitPerMin),
		slog.Int("login_rate_limit", cfg.LoginRateLimit),
		slog.Int("max_login_attempts", cfg.MaxLoginAttempts),
		slog.String("turnstile", enabledStr(cfg.TurnstileSecret != "")),
	)

	emit(
		"server.startup.redis",
		slog.String("url", maskURL(cfg.RedisURL)),
		slog.Bool("required", cfg.RedisRequired),
	)

	emit(
		"server.startup.cors",
		slog.String("origins", strings.Join(cfg.CORSOrigins, ", ")),
		slog.Int64("max_body_size", cfg.MaxBodySize),
	)

	emit(
		"server.startup.observability",
		slog.String("otlp_endpoint", nonEmpty(cfg.OTLPEndpoint, "disabled")),
		slog.String("sentry", enabledStr(cfg.SentryDSN != "")),
		slog.Bool("sentry_logs", cfg.SentryDSN != "" && cfg.SentryEnableLogs),
		slog.Float64("sentry_error_sample_rate", cfg.SentryErrorSampleRate),
		slog.Float64("sentry_trace_sample_rate", cfg.SentryTracesSampleRate),
		slog.Float64("trace_sample_ratio", cfg.TraceSampleRatio),
	)

	// In production, running without error tracking or tracing is a real
	// reliability gap (silent failures, no traces). Warn loudly rather than
	// hard-fail, so a missing DSN can't itself block the deploy.
	if cfg.AppEnv.IsProduction() {
		if cfg.SentryDSN == "" {
			logging.InfraEvent(ctx, slog.LevelWarn, "server.startup.observability.sentry_missing",
				slog.String("hint", "set SENTRY_DSN in production for error tracking"),
			)
		}
		if cfg.OTLPEndpoint == "" && (cfg.SentryDSN == "" || cfg.SentryTracesSampleRate <= 0) {
			logging.InfraEvent(ctx, slog.LevelWarn, "server.startup.observability.tracing_missing",
				slog.String("hint", "set OTLP_ENDPOINT or enable Sentry request tracing in production"),
			)
		}
	}

	emit(
		"server.startup.storage",
		slog.String("provider", cfg.StorageProvider),
		slog.String("s3_bucket", nonEmpty(cfg.S3Bucket, "not set")),
		slog.String("s3_region", nonEmpty(cfg.S3Region, "not set")),
		slog.String("file_upload_dir", cfg.FileUploadDir),
		slog.Int64("file_upload_max_mb", cfg.FileUploadMaxMB),
	)

	emit(
		"server.startup.integrations",
		slog.String("smtp", enabledStr(cfg.SMTPHost != "")),
		slog.String("resend", enabledStr(cfg.ResendAPIKey != "")),
		slog.String("openai", enabledStr(cfg.OpenAIAPIKey != "")),
		slog.String("openai_model", nonEmpty(cfg.OpenAIModel, "not set")),
		slog.String("twilio", enabledStr(cfg.TwilioAccountSID != "")),
		slog.Bool("scheduled_reports", cfg.ScheduledReportsEnabled),
	)

	emit(
		"server.startup.retention",
		slog.Int("audit_days", cfg.AuditRetentionDays),
		slog.Int("file_days", cfg.FileRetentionDays),
		slog.Int("soft_delete_days", cfg.SoftDeleteRetentionDays),
		slog.String("backup_dir", cfg.BackupDir),
		slog.Int("backup_days", cfg.BackupRetentionDays),
		slog.Bool("archival_enabled", cfg.ArchivalEnabled),
	)

	emit(
		"server.startup.logging",
		slog.Bool("debug_log_bodies", cfg.DebugLogBodies),
		slog.Int("success_sample_every", cfg.LogSuccessSampleEvery),
		slog.Int("error_burst_every", cfg.LogErrorBurstEvery),
		slog.Int("slow_request_ms", cfg.LogSlowRequestMs),
		slog.Bool("suppress_health_metrics", cfg.LogSuppressHealthMetrics),
		slog.Int("db_slow_query_ms", cfg.DBSlowQueryMs),
		slog.Int("db_slow_query_warn_ms", cfg.DBSlowQueryWarnMs),
	)

	emit("server.startup.banner_end", slog.String("marker", "end"))
}

func maskSecret(s string) string {
	if s == "" {
		return "not set"
	}
	// No characters of the secret: logs reach OTLP and Sentry, and the JWT
	// secret also signs file URLs when FILES_SIGNING_KEY is unset.
	return fmt.Sprintf("set (%d chars)", len(s))
}

func maskDSN(dsn string) string {
	if dsn == "" {
		return "not set"
	}
	// The credentials of a URL end at its last "@": a password may hold one.
	// Anything else (a key=value DSN) has no part that is safe to show.
	atIdx := strings.LastIndex(dsn, "@")
	protoIdx := strings.Index(dsn, "://")
	if atIdx < 0 || protoIdx < 0 || protoIdx >= atIdx {
		return "****"
	}
	return dsn[:protoIdx+3] + "****:****@" + dsn[atIdx+1:]
}

func maskURL(u string) string {
	if u == "" {
		return "not configured"
	}
	if strings.Contains(u, "@") {
		return maskDSN(u)
	}
	return u
}

func enabledStr(b bool) string {
	if b {
		return "enabled"
	}
	return "disabled"
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
