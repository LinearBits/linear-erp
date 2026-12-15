// Package breakglass records structured audit events when admins use break-glass overrides.
package breakglass

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	HeaderBreakGlass       = "X-Break-Glass"
	HeaderBreakGlassReason = "X-Break-Glass-Reason"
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

// Active reports whether break-glass mode is enabled in context.
func Active(ctx context.Context) bool {
	v, _ := ctx.Value(breakGlassKey{}).(bool)
	return v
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

// Log emits a structured audit event for a break-glass action.
func Log(ctx context.Context, event string, attrs ...slog.Attr) {
	base := []slog.Attr{
		slog.String("event_type", event),
		slog.String("break_glass_reason", Reason(ctx)),
	}
	base = append(base, attrs...)
	logging.InfraEvent(ctx, slog.LevelWarn, "security.break_glass", base...)
}
