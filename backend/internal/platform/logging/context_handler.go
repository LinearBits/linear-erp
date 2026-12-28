package logging

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// contextAttrsHandler attaches service metadata and request-scoped fields from
// context on each Handle call. This avoids per-call slog.Logger.With in FromContext
// while still reflecting tenant/user/module updates after auth middleware runs.
type contextAttrsHandler struct {
	inner slog.Handler
}

// NewContextAttrsHandler wraps inner so every record receives context-derived attributes.
func NewContextAttrsHandler(inner slog.Handler) slog.Handler {
	return &contextAttrsHandler{inner: inner}
}

func (h *contextAttrsHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *contextAttrsHandler) Handle(ctx context.Context, record slog.Record) error {
	mergeContextAttrsIntoRecord(ctx, &record)
	return h.inner.Handle(ctx, record)
}

func (h *contextAttrsHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextAttrsHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *contextAttrsHandler) WithGroup(name string) slog.Handler {
	return &contextAttrsHandler{inner: h.inner.WithGroup(name)}
}

func mergeContextAttrsIntoRecord(ctx context.Context, record *slog.Record) {
	attrs := make([]slog.Attr, 0, 16)
	attrs = append(
		attrs,
		slog.String(FieldService, serviceName),
		slog.String(FieldEnv, environment),
	)
	if buildSHA != "unknown" {
		attrs = append(attrs, slog.String(FieldBuildSHA, buildSHA))
	}
	if instanceID != "unknown" {
		attrs = append(attrs, slog.String(FieldInstanceID, instanceID))
	}
	if logSchemaVersion != "1" {
		attrs = append(attrs, slog.String("log_schema_version", logSchemaVersion))
	}

	pairs := []struct {
		tag string
		get func(context.Context) string
	}{
		{FieldRequestPhase, RequestPhaseFromContext},
		{FieldRequestID, RequestIDFromContext},
		{FieldTenantID, TenantIDFromContext},
		{FieldCompanyID, CompanyIDFromContext},
		{FieldUserID, UserIDFromContext},
		{FieldModule, ModuleFromContext},
		{FieldOperation, OperationFromContext},
		{FieldImpersonatorID, ImpersonatorIDFromContext},
		{FieldImpersonatorRole, ImpersonatorRoleFromContext},
	}
	for _, p := range pairs {
		if v := p.get(ctx); v != "" {
			attrs = append(attrs, slog.String(p.tag, v))
		}
	}

	// Explicitly flag if this is an impersonated request for better audit visibility.
	if ImpersonatorIDFromContext(ctx) != "" {
		attrs = append(attrs, slog.Bool(FieldIsImpersonated, true))
	}
	if reason := ImpersonationReasonFromContext(ctx); reason != "" {
		attrs = append(attrs, slog.String(FieldImpersonationReason, reason))
	}

	// Manual trace_id only when OTEL did not already attach one (see traceHandler).
	if spanCtx := trace.SpanContextFromContext(ctx); !spanCtx.HasTraceID() {
		if ts := TraceIDFromContext(ctx); ts != "" {
			attrs = append(attrs, slog.String(FieldTraceID, ts))
		}
	}
	if ts := TraceStateFromContext(ctx); ts != "" {
		if len(ts) > maxTraceStateLogLen {
			ts = ts[:maxTraceStateLogLen] + "...[truncated]"
		}
		attrs = append(attrs, slog.String(FieldTraceState, ts))
	}

	if len(attrs) > 0 {
		record.AddAttrs(attrs...)
	}
}
