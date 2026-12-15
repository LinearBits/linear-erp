// Package breakglass records structured audit events when admins use break-glass overrides.
package breakglass

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	HeaderBreakGlass       = "X-Break-Glass"
	HeaderBreakGlassReason = "X-Break-Glass-Reason"
	// MaxReasonLength bounds the reason an operator gives, which is stored
	// with every audit row the override writes.
	MaxReasonLength = 500
)

// RequestFromHTTP reads break-glass headers from an HTTP request.
func RequestFromHTTP(r *http.Request) (active bool, reason string) {
	if r == nil {
		return false, ""
	}
	active = strings.TrimSpace(r.Header.Get(HeaderBreakGlass)) == "1"
	reason = strings.TrimSpace(r.Header.Get(HeaderBreakGlassReason))
	return active, reason
}

// Active reports whether break-glass mode is enabled in context. An override
// without a reason is not one: every use must say why.
func Active(ctx context.Context) bool {
	v, _ := ctx.Value(breakGlassKey{}).(bool)
	return v && Reason(ctx) != ""
}

// Reason returns the break-glass reason from context.
func Reason(ctx context.Context) string {
	v, _ := ctx.Value(breakGlassReasonKey{}).(string)
	return v
}

// WithContext stores break-glass flags on context.
func WithContext(ctx context.Context, active bool, reason string) context.Context {
	ctx = context.WithValue(ctx, breakGlassKey{}, active)
	return context.WithValue(ctx, breakGlassReasonKey{}, strings.TrimSpace(reason))
}

type breakGlassKey struct{}
type breakGlassReasonKey struct{}

// Recorder durably records a break-glass event (audit_logs). attrs are the
// event's details, the reason among them.
type Recorder func(ctx context.Context, event string, attrs []slog.Attr)

var recorder atomic.Pointer[Recorder]

// SetRecorder installs the durable sink Log writes to besides the structured
// log; nil removes it.
func SetRecorder(r Recorder) {
	if r == nil {
		recorder.Store(nil)
		return
	}
	recorder.Store(&r)
}

// Log emits a structured audit event for a break-glass action and records it
// durably when a recorder is installed.
func Log(ctx context.Context, event string, attrs ...slog.Attr) {
	base := []slog.Attr{
		slog.String("event_type", event),
		slog.String("break_glass_reason", Reason(ctx)),
	}
	base = append(base, attrs...)
	logging.InfraEvent(ctx, slog.LevelWarn, "security.break_glass", base...)
	if r := recorder.Load(); r != nil {
		(*r)(ctx, event, base)
	}
}
