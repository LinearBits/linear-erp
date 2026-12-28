package logging

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	sharedlogging "github.com/LinearBits/linear-bits/shared/logging"
)

// LogExtras aliases shared/logging.LogExtras so standalone and embedded modes
// share identical request-scoped log enrichment storage.
type LogExtras = sharedlogging.LogExtras

// Context setters (delegated to shared/logging for unified context keys across
// Core Platform, Learn, ERP, and Jobs).

func WithRequestID(ctx context.Context, id string) context.Context {
	return sharedlogging.WithRequestID(ctx, id)
}

func WithTraceID(ctx context.Context, id string) context.Context {
	return sharedlogging.WithTraceID(ctx, id)
}

const maxTraceStateLogLen = 256

// WithTraceState stores the W3C tracestate header value (trimmed, capped) for log correlation.
func WithTraceState(ctx context.Context, state string) context.Context {
	return sharedlogging.WithTraceState(ctx, state)
}

func WithTenantID(ctx context.Context, id string) context.Context {
	return sharedlogging.WithTenantID(ctx, id)
}

func WithCompanyID(ctx context.Context, id string) context.Context {
	return sharedlogging.WithCompanyID(ctx, id)
}

func WithUserID(ctx context.Context, id string) context.Context {
	return sharedlogging.WithUserID(ctx, id)
}

func WithModule(ctx context.Context, module string) context.Context {
	return sharedlogging.WithModule(ctx, module)
}

func WithOperationName(ctx context.Context, op string) context.Context {
	return sharedlogging.WithOperationName(ctx, op)
}

func WithRequestPhase(ctx context.Context, phase string) context.Context {
	return sharedlogging.WithRequestPhase(ctx, phase)
}

func WithImpersonator(ctx context.Context, id, role string) context.Context {
	return sharedlogging.WithImpersonator(ctx, id, role)
}

func WithImpersonationReason(ctx context.Context, reason string) context.Context {
	return sharedlogging.WithImpersonationReason(ctx, reason)
}

// WithOperation sets both module and operation on the context in one call.
func WithOperation(ctx context.Context, module, operation string) context.Context {
	return sharedlogging.WithOperation(ctx, module, operation)
}

// RootContext returns a background context with module and operation set for
// logs that are not tied to an HTTP request (startup, jobs, infra init).
func RootContext(module, operation string) context.Context {
	return sharedlogging.RootContext(module, operation)
}

// DetachedOperationContext creates a new background-rooted context for work
// that must outlive the original request while preserving correlation and
// audit metadata from src when present.
func DetachedOperationContext(src context.Context, module, operation string) context.Context {
	return sharedlogging.DetachedOperationContext(src, module, operation)
}

// WithAuditScope attaches tenant, company, and user identifiers to ctx so
// background workers (outbox poller, job runner) emit the same structured audit
// fields as HTTP handlers. Empty strings are skipped.
func WithAuditScope(ctx context.Context, tenantID, companyID, userID string) context.Context {
	return sharedlogging.WithAuditScope(ctx, tenantID, companyID, userID)
}

// PropagateAuditScope copies tenant/company/user identifiers from src onto dst
// when present. Used by the job runner to inherit scope from the app lifecycle
// context without overwriting values already set on dst.
func PropagateAuditScope(dst, src context.Context) context.Context {
	return sharedlogging.PropagateAuditScope(dst, src)
}

// WithRequestLogExtras adds a mutable LogExtras to context. The request logger creates this;
// handlers call SetRequestLogTarget to populate entity/action before the logger's defer runs.
func WithRequestLogExtras(ctx context.Context, extras *LogExtras) context.Context {
	return sharedlogging.WithRequestLogExtras(ctx, extras)
}

// WithLogger injects a pre-configured logger into the context.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return sharedlogging.WithLogger(ctx, logger)
}

// L returns the logger from context or the default logger. Context fields are merged
// at record time by ContextAttrsHandler on the default handler chain.
func L(ctx context.Context) *slog.Logger {
	return sharedlogging.L(ctx)
}

// SetRequestLogTarget sets entity and action on the log extras in ctx. Call from handlers
// (e.g. FunctionHandler) to enrich request logs with operation context.
func SetRequestLogTarget(ctx context.Context, entity, action string) {
	sharedlogging.SetRequestLogTarget(ctx, entity, action)
}

func SetRequestLogIdentity(ctx context.Context, tenantID, companyID, userID string) {
	sharedlogging.SetRequestLogIdentity(ctx, tenantID, companyID, userID)
}

// SetRequestLogResourceKeys sets optional resource and idempotency identifiers for http.request.completed.
func SetRequestLogResourceKeys(ctx context.Context, resourceID, idempotencyKey string) {
	sharedlogging.SetRequestLogResourceKeys(ctx, resourceID, idempotencyKey)
}

// RequestResourceFromLogExtras returns resource_id and idempotency_key from log extras.
func RequestResourceFromLogExtras(ctx context.Context) (resourceID, idempotencyKey string) {
	return sharedlogging.RequestResourceFromLogExtras(ctx)
}

// GetRequestLogExtras returns entity and action from the log extras in ctx. Used by the request logger.
func GetRequestLogExtras(ctx context.Context) (entity, action string) {
	return sharedlogging.GetRequestLogExtras(ctx)
}

func RequestIdentityFromLogExtras(ctx context.Context) (tenantID, companyID, userID string) {
	return sharedlogging.RequestIdentityFromLogExtras(ctx)
}

// Context getters

func RequestIDFromContext(ctx context.Context) string {
	return sharedlogging.RequestIDFromContext(ctx)
}

func TraceIDFromContext(ctx context.Context) string {
	return sharedlogging.TraceIDFromContext(ctx)
}

func TraceStateFromContext(ctx context.Context) string {
	return sharedlogging.TraceStateFromContext(ctx)
}

func TenantIDFromContext(ctx context.Context) string {
	return sharedlogging.TenantIDFromContext(ctx)
}

func CompanyIDFromContext(ctx context.Context) string {
	return sharedlogging.CompanyIDFromContext(ctx)
}

func UserIDFromContext(ctx context.Context) string {
	return sharedlogging.UserIDFromContext(ctx)
}

func ModuleFromContext(ctx context.Context) string {
	return sharedlogging.ModuleFromContext(ctx)
}

func OperationFromContext(ctx context.Context) string {
	return sharedlogging.OperationFromContext(ctx)
}

func RequestPhaseFromContext(ctx context.Context) string {
	return sharedlogging.RequestPhaseFromContext(ctx)
}

func ImpersonatorIDFromContext(ctx context.Context) string {
	return sharedlogging.ImpersonatorIDFromContext(ctx)
}

func ImpersonatorRoleFromContext(ctx context.Context) string {
	return sharedlogging.ImpersonatorRoleFromContext(ctx)
}

// CompactRoute shortens route paths for cleaner logs.
func CompactRoute(routePath string) string {
	// Functions: fn:name
	if idx := strings.Index(routePath, "/functions/"); idx >= 0 {
		suffix := routePath[idx+len("/functions/"):]
		if fn := strings.Split(suffix, "/")[0]; fn != "" {
			return "fn:" + fn
		}
	}
	// Entities: ent:EntityName
	if idx := strings.Index(routePath, "/entities/"); idx >= 0 {
		suffix := routePath[idx+len("/entities/"):]
		if ent := strings.Split(suffix, "/")[0]; ent != "" && ent != "{" {
			return "ent:" + ent
		}
	}
	// Auth: auth:action
	if idx := strings.Index(routePath, "/auth/"); idx >= 0 {
		suffix := routePath[idx+len("/auth/"):]
		if act := strings.Split(suffix, "/")[0]; act != "" && act != "{" {
			return "auth:" + act
		}
	}
	// Common patterns
	if strings.Contains(routePath, "/export") {
		return "export"
	}
	if strings.Contains(routePath, "/files") {
		return "files"
	}
	if strings.Contains(routePath, "/integrations/") {
		return "integrations"
	}
	return routePath
}

// ErrorEnvelope holds extracted fields from the standard API error JSON envelope.
type ErrorEnvelope struct {
	Code      string
	Message   string
	ErrorCode int
	Details   bool
	Fields    map[string]any
}

// ExtractErrorFromJSON parses a bounded JSON response body for the unified
// top-level RFC 7807 Problem envelope, falling back to legacy nested {"error": {...}}.
func ExtractErrorFromJSON(body []byte) *ErrorEnvelope {
	const maxErrorEnvelopeParse = 8 * 1024
	const maxErrorMessageLogLen = 512

	if len(body) == 0 || len(body) > maxErrorEnvelopeParse {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}

	source := root
	if nested, ok := root["error"].(map[string]any); ok && len(nested) > 0 {
		source = nested
	}

	code, _ := source["code"].(string)
	msg, _ := source["detail"].(string)
	if msg == "" {
		msg, _ = source["message"].(string)
	}
	if msg == "" {
		if errStr, ok := source["error"].(string); ok {
			msg = errStr
		}
	}
	if code == "" && msg == "" {
		return nil
	}
	if len(msg) > maxErrorMessageLogLen {
		msg = msg[:maxErrorMessageLogLen] + "...[truncated]"
	}
	errorCode := 0
	switch v := source["error_code"].(type) {
	case int:
		errorCode = v
	case int32:
		errorCode = int(v)
	case int64:
		errorCode = int(v)
	case float64:
		errorCode = int(v)
	}
	fields := sanitizeMap(source, 0, true)
	return &ErrorEnvelope{
		Code:      code,
		Message:   msg,
		ErrorCode: errorCode,
		Details:   source["details"] != nil,
		Fields:    fields,
	}
}
