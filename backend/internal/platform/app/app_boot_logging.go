package app

import (
	"log/slog"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func configureBootLogging(cfg platformcfg.Config, otlpLogHandler slog.Handler) {
	// Environment-aware logger: colors on TTY/dev, JSON in prod/CI.
	logging.Configure(logging.Config{
		Level:       cfg.LogLevel,
		Service:     cfg.AppName,
		Env:         string(cfg.AppEnv),
		BuildSHA:    buildinfo.CommitSHA(),
		InstanceID:  os.Getenv("INSTANCE_ID"),
		ConsoleMode: cfg.LogConsoleMode,
		FilePath:    cfg.LogFilePath,
		FileLevel:   cfg.LogFileLevel,
		ExtraHandlers: []slog.Handler{
			otlpLogHandler,
			observability.NewSentryLogHandler(cfg.SentryLogLevel),
		},
		LocalDev:      cfg.AppEnv.IsDevelopment() && logging.ShouldUseColorForDevelopment(),
		ShrinkConsole: cfg.AppEnv.IsDevelopment() && cfg.LogDevConsoleShrink,
		AddSource:     cfg.AppEnv.IsDevelopment() || strings.ToLower(cfg.LogLevel) == "debug",
	})
	logging.ConfigureErrorLogBurstEvery(cfg.LogErrorBurstEvery)
	ratelimit.ConfigureRateLimitRejectLogSampling(cfg.LogRateLimitRejectSampleEvery)
	// Number of trusted reverse proxies in front of the app, so the rate-limit key
	// derives the real client IP from X-Forwarded-For instead of a spoofable edge.
	ratelimit.ConfigureTrustedProxyCount(cfg.HTTPTrustedProxyCount)
	platformhttp.ConfigureAllowlistTrustedProxyCount(cfg.HTTPTrustedProxyCount)
	LogStartupBanner(cfg)
}
