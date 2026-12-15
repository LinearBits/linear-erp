package http

import (
	"context"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// TraceparentContextMiddleware parses W3C traceparent and tracestate headers: sets trace_id on the
// request context when OTEL has not already populated it, and stores tracestate for log correlation.
func TraceparentContextMiddleware(enabled bool) func(http.Handler) http.Handler {
	if !enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if logging.TraceIDFromContext(ctx) == "" {
				if tid := parseTraceparentTraceID(r.Header.Get("traceparent")); tid != "" {
					ctx = logging.WithTraceID(ctx, tid)
				}
			}
			if ts := strings.TrimSpace(r.Header.Get("tracestate")); ts != "" {
				if _, err := trace.ParseTraceState(ts); err == nil {
					ctx = logging.WithTraceState(ctx, ts)
				}
			}
			r = r.WithContext(ctx)
			next.ServeHTTP(w, r)
		})
	}
}

func parseTraceparentTraceID(h string) string {
	header := http.Header{"Traceparent": []string{strings.TrimSpace(h)}}
	ctx := (propagation.TraceContext{}).Extract(context.Background(), propagation.HeaderCarrier(header))
	span := trace.SpanContextFromContext(ctx)
	if !span.IsValid() {
		return ""
	}
	return span.TraceID().String()
}
