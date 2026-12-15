package logging

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

const (
	httpRequestStartedEvent   = "http.request.started"
	httpRequestCompletedEvent = "http.request.completed"
)

// essentialConsoleHandler filters noisy attrs before writing to stdout.
// It is intended for local development readability while preserving full data
// for non-console sinks.
type essentialConsoleHandler struct {
	inner slog.Handler
}

func NewEssentialConsoleHandler(inner slog.Handler) slog.Handler {
	if inner == nil {
		return nil
	}
	return &essentialConsoleHandler{inner: inner}
}

func (h *essentialConsoleHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

type logContext struct {
	event      string
	method     string
	path       string
	status     int
	durationMS float64
	module     string
	operation  string
	userID     string
	tenantID   string
	traceID    string
	requestID  string
	errorMsg   string
}

func (h *essentialConsoleHandler) Handle(ctx context.Context, record slog.Record) error {
	lc := h.extractLogContext(record)

	if shouldSkipEssentialConsoleRecord(lc.event) {
		return nil
	}

	msg := h.formatEnrichedMessage(record.Message, lc, record.Level)
	filtered := slog.NewRecord(record.Time, record.Level, msg, record.PC)

	record.Attrs(func(attr slog.Attr) bool {
		if h.shouldKeepAttr(attr.Key, lc) {
			val := attr.Value
			// Truncate long IDs for better console display
			if isLongIDKey(attr.Key) && val.Kind() == slog.KindString {
				s := val.String()
				if len(s) > 8 {
					val = slog.StringValue(s[:8])
				}
			}
			filtered.AddAttrs(slog.Attr{Key: attr.Key, Value: val})
		}
		return true
	})

	return h.inner.Handle(ctx, filtered)
}

func (h *essentialConsoleHandler) extractLogContext(record slog.Record) *logContext {
	lc := &logContext{}
	record.Attrs(func(attr slog.Attr) bool {
		key := strings.ToLower(strings.TrimSpace(attr.Key))
		switch key {
		case FieldEvent:
			lc.event = strings.ToLower(attr.Value.String())
		case "method":
			lc.method = attr.Value.String()
		case "path":
			lc.path = attr.Value.String()
		case "status":
			lc.status = coerceHTTPStatus(attr.Value)
		case "duration_ms", "elapsed_ms":
			lc.durationMS = coerceDurationMillis(attr.Value)
		case FieldModule:
			lc.module = attr.Value.String()
		case FieldOperation:
			lc.operation = attr.Value.String()
		case FieldUserID:
			lc.userID = attr.Value.String()
		case FieldTenantID:
			lc.tenantID = attr.Value.String()
		case FieldTraceID:
			lc.traceID = attr.Value.String()
		case FieldRequestID:
			lc.requestID = attr.Value.String()
		case "error":
			lc.errorMsg = attr.Value.String()
		}
		return true
	})
	return lc
}

// coerceHTTPStatus extracts an HTTP-style status code for console enrichment.
// Logs may use slog.Int (e.g. HTTP) or slog.String (e.g. Redis "ok"); only
// numeric string/int forms populate lc.status — non-numeric strings leave 0.
func coerceHTTPStatus(v slog.Value) int {
	switch v.Kind() {
	case slog.KindInt64:
		return int(v.Int64())
	case slog.KindUint64:
		return int(v.Uint64())
	case slog.KindString:
		s := strings.TrimSpace(v.String())
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		return 0
	default:
		return 0
	}
}

// coerceDurationMillis reads duration_ms / elapsed_ms-style attrs without
// assuming Float64 (callers may log Int64 milliseconds).
func coerceDurationMillis(v slog.Value) float64 {
	switch v.Kind() {
	case slog.KindFloat64:
		return v.Float64()
	case slog.KindInt64:
		return float64(v.Int64())
	case slog.KindUint64:
		return float64(v.Uint64())
	case slog.KindDuration:
		return float64(v.Duration().Milliseconds())
	default:
		return 0
	}
}

func (h *essentialConsoleHandler) formatEnrichedMessage(baseMsg string, lc *logContext, level slog.Level) string {
	if lc.event == httpRequestCompletedEvent {
		emoji := "✅"
		if lc.status >= 500 {
			emoji = "❌"
		} else if lc.status >= 400 {
			emoji = "⚠️"
		}

		duration := ""
		if lc.durationMS > 0 {
			duration = fmt.Sprintf(" (%0.2fms)", lc.durationMS)
		}

		methodStr := strings.ToUpper(lc.method)
		if methodStr == "" {
			methodStr = "HTTP"
		}
		return fmt.Sprintf("%s %-7s %s -> %d%s", emoji, methodStr, lc.path, lc.status, duration)
	}

	// Prefix with module/operation if available
	prefix := ""
	if lc.module != "" {
		if lc.operation != "" {
			prefix = fmt.Sprintf("[%s:%s] ", lc.module, lc.operation)
		} else {
			prefix = fmt.Sprintf("[%s] ", lc.module)
		}
	}

	// Add status emojis for non-HTTP logs too
	statusEmoji := ""
	if level >= slog.LevelError {
		statusEmoji = "❌ "
	} else if level >= slog.LevelWarn {
		statusEmoji = "⚠️ "
	}

	return statusEmoji + prefix + baseMsg
}

func isPanicInfraEvent(event string) bool {
	switch event {
	case "server.process.panic_recovered", "observability.panic.captured":
		return true
	default:
		return false
	}
}

func (h *essentialConsoleHandler) shouldKeepAttr(key string, lc *logContext) bool {
	key = strings.ToLower(strings.TrimSpace(key))

	if lc != nil && isPanicInfraEvent(lc.event) {
		switch key {
		case "panic", "value", "stack", "stack_signature", "event_id":
			return true
		}
	}
	if lc != nil && lc.event == "db.query.slow" {
		switch key {
		case "duration", "query_name":
			return true
		}
	}

	// Drop keys already in the enriched message
	switch key {
	case FieldEvent, "method", "path", "status", "duration_ms", "elapsed_ms":
		return false
	case FieldModule, FieldOperation:
		return false
	}

	// Keep essential context
	switch key {
	case FieldUserID, FieldTenantID, FieldTraceID, FieldRequestID:
		return true
	case "error", FieldErrorKind, FieldFailureReason:
		return true
	case "code", "error_code":
		return true
	case "secure_company_id", "header_company_id":
		return true
	}

	return false
}

func isLongIDKey(key string) bool {
	key = strings.ToLower(key)
	return key == FieldTraceID || key == FieldRequestID
}

func shouldSkipEssentialConsoleRecord(event string) bool {
	return event == httpRequestStartedEvent
}

func (h *essentialConsoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &essentialConsoleHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *essentialConsoleHandler) WithGroup(name string) slog.Handler {
	return &essentialConsoleHandler{inner: h.inner.WithGroup(name)}
}
