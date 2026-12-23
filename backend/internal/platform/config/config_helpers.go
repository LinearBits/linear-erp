package config

import (
	"crypto/rand"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// generateRandomDevSecret returns a cryptographically random development JWT secret.
func generateRandomDevSecret() string {
	return rand.Text() + rand.Text()
}

// applyDevelopmentDefaultRateLimits raises API and login rate ceilings for local
// development when RATE_LIMIT_PER_MIN / LOGIN_RATE_LIMIT_PER_MIN are not set in the
// environment. The envDefault (100000) is applied as requests per minute to
// DistributedRateLimitMiddleware (see internal/platform/http/rate_limit.go), but
// local headless suites (e.g. Bruno) can still exceed that; when RATE_LIMIT_PER_MIN is
// unset in development we bump further to devDefaultAPIRequestsPerMinute. Production
// and staging are unchanged; operators who set these variables explicitly keep
// full control.
func applyDevelopmentDefaultRateLimits(cfg *Config) {
	if cfg == nil || !cfg.AppEnv.IsDevelopment() {
		return
	}
	// The 100k ceiling is an explicit local opt-in. A shared host that happens
	// to say APP_ENV=development keeps the configured limit.
	if strings.TrimSpace(os.Getenv("RELAX_DEV_RATE_LIMITS")) != "1" {
		return
	}
	const (
		devDefaultAPIRequestsPerMinute   = 100000
		devDefaultLoginRequestsPerMinute = 120
	)
	if strings.TrimSpace(os.Getenv("RATE_LIMIT_PER_MIN")) == "" && cfg.RateLimitPerMin > 0 {
		cfg.RateLimitPerMin = devDefaultAPIRequestsPerMinute
	}
	if strings.TrimSpace(os.Getenv("LOGIN_RATE_LIMIT_PER_MIN")) == "" && cfg.LoginRateLimit > 0 {
		cfg.LoginRateLimit = devDefaultLoginRequestsPerMinute
	}
	// Prod-like caps in .env (e.g. RATE_LIMIT_PER_MIN=100) still break full local Bruno runs (~400+ writes/min).
	// Run with APP_ENV=test to exercise the configured limits in-process.
	if cfg.RateLimitPerMin > 0 && cfg.RateLimitPerMin < devDefaultAPIRequestsPerMinute {
		cfg.RateLimitPerMin = devDefaultAPIRequestsPerMinute
	}
	if cfg.LoginRateLimit > 0 && cfg.LoginRateLimit < 60 {
		cfg.LoginRateLimit = devDefaultLoginRequestsPerMinute
	}
}

// reservedSenderNames reads MAIL_RESERVED_SENDER_NAMES; "none" reserves nothing,
// since an empty value means the default.
func reservedSenderNames(raw string) []string {
	if strings.EqualFold(strings.TrimSpace(raw), "none") {
		return nil
	}
	return ParseCSV(raw)
}

// parseKeyValueIntMap parses comma-separated key=value pairs (e.g. "fn_a=30,fn_b=60").
func parseKeyValueIntMap(raw string) map[string]int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := make(map[string]int)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			attrs := []slog.Attr{
				slog.String("key", k),
				slog.String("value", v),
				slog.String(logging.FieldFailureLocation, "config.parseKeyValueIntMap"),
			}
			if err != nil {
				attrs = append(attrs, logging.ErrorAttr(err))
			}
			logging.InfraEvent(
				logging.RootContext("config", "parse_kv_int_map"),
				slog.LevelWarn,
				"config.kv_int_map.invalid_entry",
				attrs...,
			)
			continue
		}
		out[k] = n
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
