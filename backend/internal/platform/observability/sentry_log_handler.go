package observability

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/getsentry/sentry-go"
)

type sentryLogHandler struct {
	minLevel             slog.Level
	attrs                []slog.Attr
	groups               []string
	invalidWSAuthCounter *atomic.Uint64
}

const sentryRepeatedWSAuthLogEvery uint64 = 100

type sentryLogDecision struct {
	emit            bool
	sampled         bool
	occurrence      uint64
	suppressedCount uint64
}

// NewSentryLogHandler forwards structured records to Sentry Logs. Logging's
// fanout wraps this handler in its standard redaction layer before use.
func NewSentryLogHandler(level string) slog.Handler {
	return &sentryLogHandler{
		minLevel:             parseSentryLogLevel(level),
		invalidWSAuthCounter: &atomic.Uint64{},
	}
}

func parseSentryLogLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "error":
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}

func (h *sentryLogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return sentryActive.Load() && sentryLogsEnabled.Load() && level >= h.minLevel
}

func (h *sentryLogHandler) Handle(ctx context.Context, record slog.Record) error {
	if !h.Enabled(ctx, record.Level) {
		return nil
	}
	decision := h.decide(record)
	if !decision.emit {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	logger := sentry.NewLogger(ctx)
	var entry sentry.LogEntry
	switch {
	case record.Level >= slog.LevelError+4:
		entry = logger.LFatal()
	case record.Level >= slog.LevelError:
		entry = logger.Error()
	case record.Level >= slog.LevelWarn:
		entry = logger.Warn()
	case record.Level >= slog.LevelInfo:
		entry = logger.Info()
	default:
		entry = logger.Debug()
	}
	entry = entry.WithCtx(ctx)
	for _, attr := range h.attrs {
		entry = addSentryLogAttr(entry, h.groups, attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		entry = addSentryLogAttr(entry, h.groups, attr)
		return true
	})
	if decision.sampled {
		entry = entry.Int64("sentry.sampling.occurrence", sentrySamplingInt64(decision.occurrence))
		entry = entry.Int64("sentry.sampling.suppressed_count", sentrySamplingInt64(decision.suppressedCount))
	}
	entry.Emit(privacySafeSentryString(record.Message))
	return nil
}

func (h *sentryLogHandler) decide(record slog.Record) sentryLogDecision {
	if record.Level >= slog.LevelError {
		return sentryLogDecision{emit: true}
	}
	if record.Message == "http.request.completed" && h.isWSUnauthorizedRecord(record) {
		return sentryLogDecision{}
	}
	if record.Message != "ws.auth.invalid_token" || h.invalidWSAuthCounter == nil {
		return sentryLogDecision{emit: true}
	}
	count := h.invalidWSAuthCounter.Add(1)
	if count != 1 && count%sentryRepeatedWSAuthLogEvery != 0 {
		return sentryLogDecision{}
	}
	emittedCount := uint64(1)
	if count > 1 {
		emittedCount += count / sentryRepeatedWSAuthLogEvery
	}
	return sentryLogDecision{
		emit:            true,
		sampled:         true,
		occurrence:      count,
		suppressedCount: count - emittedCount,
	}
}

func sentrySamplingInt64(value uint64) int64 {
	if value > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(value)
}

func (h *sentryLogHandler) isWSUnauthorizedRecord(record slog.Record) bool {
	var route string
	var status uint64
	var inspect func(slog.Attr)
	inspect = func(attr slog.Attr) {
		attr.Value = attr.Value.Resolve()
		if attr.Value.Kind() == slog.KindGroup {
			for _, nested := range attr.Value.Group() {
				inspect(nested)
			}
			return
		}
		switch attr.Key {
		case "route":
			if attr.Value.Kind() == slog.KindString {
				route = attr.Value.String()
			}
		case "status":
			switch attr.Value.Kind() {
			case slog.KindInt64:
				if value := attr.Value.Int64(); value >= 0 {
					status = uint64(value)
				}
			case slog.KindUint64:
				status = attr.Value.Uint64()
			}
		}
	}
	for _, attr := range h.attrs {
		inspect(attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		inspect(attr)
		return true
	})
	return route == "/api/v1/ws" && status == uint64(http.StatusUnauthorized)
}

func (h *sentryLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	copyAttrs := append([]slog.Attr(nil), h.attrs...)
	copyAttrs = append(copyAttrs, attrs...)
	return &sentryLogHandler{
		minLevel:             h.minLevel,
		attrs:                copyAttrs,
		groups:               append([]string(nil), h.groups...),
		invalidWSAuthCounter: h.invalidWSAuthCounter,
	}
}

func (h *sentryLogHandler) WithGroup(name string) slog.Handler {
	groups := append([]string(nil), h.groups...)
	if name = strings.TrimSpace(name); name != "" {
		groups = append(groups, name)
	}
	return &sentryLogHandler{
		minLevel:             h.minLevel,
		attrs:                append([]slog.Attr(nil), h.attrs...),
		groups:               groups,
		invalidWSAuthCounter: h.invalidWSAuthCounter,
	}
}

func addSentryLogAttr(entry sentry.LogEntry, groups []string, attr slog.Attr) sentry.LogEntry {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return entry
	}
	if attr.Value.Kind() == slog.KindGroup {
		nestedGroups := append([]string(nil), groups...)
		if attr.Key != "" {
			nestedGroups = append(nestedGroups, attr.Key)
		}
		for _, nested := range attr.Value.Group() {
			entry = addSentryLogAttr(entry, nestedGroups, nested)
		}
		return entry
	}

	keyParts := append([]string(nil), groups...)
	if attr.Key != "" {
		keyParts = append(keyParts, attr.Key)
	}
	key := strings.Join(keyParts, ".")
	if unsafeSentryField(key) {
		return entry
	}

	switch attr.Value.Kind() {
	case slog.KindBool:
		return entry.Bool(key, attr.Value.Bool())
	case slog.KindDuration:
		return entry.String(key, attr.Value.Duration().String())
	case slog.KindFloat64:
		return entry.Float64(key, attr.Value.Float64())
	case slog.KindInt64:
		return entry.Int64(key, attr.Value.Int64())
	case slog.KindString:
		return entry.String(key, privacySafeSentryString(attr.Value.String()))
	case slog.KindTime:
		return entry.String(key, attr.Value.Time().UTC().Format(time.RFC3339Nano))
	case slog.KindUint64:
		value := attr.Value.Uint64()
		if value <= math.MaxInt64 {
			return entry.Int64(key, int64(value))
		}
		return entry.String(key, strconv.FormatUint(value, 10))
	default:
		return entry.String(key, sentryStringValue(attr.Value.Any()))
	}
}
