package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"
	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var posthogActive atomic.Bool

const defaultPostHogHost = "https://us.i.posthog.com"

// posthogClient bounds each capture independently of the caller's context.
var posthogClient = egress.NewClient(egress.Options{Name: "posthog", Timeout: 5 * time.Second})

type posthogConfig struct {
	key  string
	host string
}

var (
	posthogCfgOnce sync.Once
	posthogCfg     posthogConfig
)

func loadPostHogConfig() posthogConfig {
	posthogCfgOnce.Do(func() {
		posthogCfg.key = strings.TrimSpace(os.Getenv("POSTHOG_API_KEY"))
		posthogCfg.host = strings.TrimSpace(os.Getenv("POSTHOG_HOST"))
		if posthogCfg.host == "" {
			posthogCfg.host = defaultPostHogHost
		}
	})
	return posthogCfg
}

// InitPostHog enables optional product analytics when POSTHOG_API_KEY is set.
// When disabled, CapturePostHogEvent is a structured-log no-op.
func InitPostHog() {
	cfg := loadPostHogConfig()
	if cfg.key == "" {
		posthogActive.Store(false)
		return
	}
	posthogActive.Store(true)
	logging.InfraEvent(
		logging.RootContext("observability", "posthog"),
		slog.LevelInfo, "observability.posthog.enabled",
		slog.String("host", cfg.host),
	)
}

// CapturePostHogEvent sends a server-side capture to PostHog when configured.
func CapturePostHogEvent(ctx context.Context, distinctID, event string, properties map[string]any) {
	if event == "" {
		return
	}
	if distinctID == "" {
		distinctID = "server"
	}
	if !posthogActive.Load() {
		return
	}
	logAttrs := []slog.Attr{
		slog.String("event_type", event),
		slog.String("distinct_id", distinctID),
	}
	if len(properties) > 0 {
		logAttrs = append(logAttrs, slog.Any("properties", properties))
	}
	logging.InfraEvent(ctx, slog.LevelDebug, "observability.posthog.capture", logAttrs...)

	cfg := loadPostHogConfig()
	body, err := json.Marshal(map[string]any{
		"api_key":     cfg.key,
		"event":       event,
		"distinct_id": distinctID,
		"properties":  properties,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}

	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if posthogCaptureOnce(ctx, cfg, body) {
			return
		}
		if attempt < maxAttempts {
			if err := safe.SleepContext(ctx, time.Duration(attempt*100)*time.Millisecond); err != nil {
				return
			}
		}
	}
}

func posthogCaptureOnce(ctx context.Context, cfg posthogConfig, body []byte) bool {
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(cfg.host, "/")+"/capture/", bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := posthogClient.Do(req)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "observability.posthog.capture_failed", logging.ErrorAttr(err))
		return false
	}
	defer func() { _ = safe.DrainAndClose(resp.Body, safe.DefaultMaxDrainBytes) }()
	if resp.StatusCode >= 300 {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "observability.posthog.capture_failed",
			slog.Int("status", resp.StatusCode),
		)
		return false
	}
	return true
}
