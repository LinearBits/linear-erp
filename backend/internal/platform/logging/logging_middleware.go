package logging

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
)

// LogExtras holds mutable request-scoped fields for log enrichment (e.g. entity/action for entity REST handlers).
// Handlers mutate it via SetRequestLogTarget; the request logger reads it in its defer.
type LogExtras struct {
	Entity         string
	Action         string
	TenantID       string
	CompanyID      string
	UserID         string
	ResourceID     string
	IdempotencyKey string
}

// Context setters

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func WithTraceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceIDKey, id)
}

const (
	maxTraceStateContextLen = 512
	maxTraceStateLogLen     = 256
)

// WithTraceState stores the W3C tracestate header value (trimmed, capped) for log correlation.
func WithTraceState(ctx context.Context, state string) context.Context {
	state = strings.TrimSpace(state)
	if state == "" {
		return ctx
	}
	if len(state) > maxTraceStateContextLen {
		state = state[:maxTraceStateContextLen] + "...[truncated]"
	}
	return context.WithValue(ctx, traceStateKey, state)
}

func WithTenantID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, tenantIDKey, id)
}

func WithCompanyID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, companyIDKey, id)
}

func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func WithModule(ctx context.Context, module string) context.Context {
	return context.WithValue(ctx, moduleKey, module)
}

func WithOperationName(ctx context.Context, op string) context.Context {
	return context.WithValue(ctx, operationKey, op)
}

func WithRequestPhase(ctx context.Context, phase string) context.Context {
	return context.WithValue(ctx, phaseKey, phase)
}

func WithImpersonator(ctx context.Context, id, role string) context.Context {
	if id != "" {
		ctx = context.WithValue(ctx, impersonatorIDKey, id)
	}
	if role != "" {
		ctx = context.WithValue(ctx, impersonatorRoleKey, role)
	}
	return ctx
}

func WithImpersonationReason(ctx context.Context, reason string) context.Context {
	if reason != "" {
		ctx = context.WithValue(ctx, impersonationReasonKey, reason)
	}
	return ctx
}

// WithOperation sets both module and operation on the context in one call.
func WithOperation(ctx context.Context, module, operation string) context.Context {
	ctx = WithModule(ctx, module)
	ctx = WithOperationName(ctx, operation)
	return ctx
}

// RootContext returns a background context with module and operation set for
// logs that are not tied to an HTTP request (startup, jobs, infra init).
func RootContext(module, operation string) context.Context {
	return WithOperation(context.Background(), module, operation)
}

// DetachedOperationContext creates a new background-rooted context for work
// that must outlive the original request while preserving correlation and
// audit metadata from src when present.
func DetachedOperationContext(src context.Context, module, operation string) context.Context {
	ctx := RootContext(module, operation)
	if src == nil {
		return ctx
	}
	ctx = PropagateAuditScope(ctx, src)
	if requestID := RequestIDFromContext(src); requestID != "" {
		ctx = WithRequestID(ctx, requestID)
	}
	if traceID := TraceIDFromContext(src); traceID != "" {
		ctx = WithTraceID(ctx, traceID)
	}
	if traceState := TraceStateFromContext(src); traceState != "" {
		ctx = WithTraceState(ctx, traceState)
	}
	if phase := RequestPhaseFromContext(src); phase != "" {
		ctx = WithRequestPhase(ctx, phase)
	}
	if impersonatorID := ImpersonatorIDFromContext(src); impersonatorID != "" {
		ctx = WithImpersonator(ctx, impersonatorID, ImpersonatorRoleFromContext(src))
	}
	return ctx
}

// WithAuditScope attaches tenant, company, and user identifiers to ctx so
// background workers (outbox poller, job runner) emit the same structured audit
// fields as HTTP handlers. Empty strings are skipped.
func WithAuditScope(ctx context.Context, tenantID, companyID, userID string) context.Context {
	if tenantID != "" {
		ctx = WithTenantID(ctx, tenantID)
	}
	if companyID != "" {
		ctx = WithCompanyID(ctx, companyID)
	}
	if userID != "" {
		ctx = WithUserID(ctx, userID)
	}
	return ctx
}

// PropagateAuditScope copies tenant/company/user identifiers from src onto dst
// when present. Used by the job runner to inherit scope from the app lifecycle
// context without overwriting values already set on dst.
func PropagateAuditScope(dst, src context.Context) context.Context {
	if dst == nil {
		dst = RootContext("logging", "propagate_audit_scope")
	}
	if src == nil {
		return dst
	}
	return WithAuditScope(
		dst,
		TenantIDFromContext(src),
		CompanyIDFromContext(src),
		UserIDFromContext(src),
	)
}

// WithRequestLogExtras adds a mutable LogExtras to context. The request logger creates this;
// handlers call SetRequestLogTarget to populate entity/action before the logger's defer runs.
func WithRequestLogExtras(ctx context.Context, extras *LogExtras) context.Context {
	return context.WithValue(ctx, logExtrasKey, extras)
}

// WithLogger injects a pre-configured logger into the context.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// L returns the logger from context or the default logger. Context fields are merged
// at record time by ContextAttrsHandler on the default handler chain.
func L(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	if l, ok := ctx.Value(loggerKey).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// SetRequestLogTarget sets entity and action on the log extras in ctx. Call from handlers
// (e.g. FunctionHandler) to enrich request logs with operation context.
func SetRequestLogTarget(ctx context.Context, entity, action string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		e.Entity = entity
		e.Action = action
	}
}

func SetRequestLogIdentity(ctx context.Context, tenantID, companyID, userID string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		if tenantID != "" {
			e.TenantID = tenantID
		}
		if companyID != "" {
			e.CompanyID = companyID
		}
		if userID != "" {
			e.UserID = userID
		}
	}
}

// SetRequestLogResourceKeys sets optional resource and idempotency identifiers for http.request.completed.
func SetRequestLogResourceKeys(ctx context.Context, resourceID, idempotencyKey string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		if resourceID != "" {
			e.ResourceID = resourceID
		}
		if idempotencyKey != "" {
			e.IdempotencyKey = idempotencyKey
		}
	}
}

// RequestResourceFromLogExtras returns resource_id and idempotency_key from log extras.
func RequestResourceFromLogExtras(ctx context.Context) (resourceID, idempotencyKey string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		return e.ResourceID, e.IdempotencyKey
	}
	return "", ""
}

// GetRequestLogExtras returns entity and action from the log extras in ctx. Used by the request logger.
func GetRequestLogExtras(ctx context.Context) (entity, action string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		return e.Entity, e.Action
	}
	return "", ""
}

func RequestIdentityFromLogExtras(ctx context.Context) (tenantID, companyID, userID string) {
	if e, ok := ctx.Value(logExtrasKey).(*LogExtras); ok && e != nil {
		return e.TenantID, e.CompanyID, e.UserID
	}
	return "", "", ""
}

// Context getters

func RequestIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, requestIDKey)
}

func TraceIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, traceIDKey)
}

func TraceStateFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, traceStateKey)
}

func TenantIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, tenantIDKey)
}

func CompanyIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, companyIDKey)
}

func UserIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, userIDKey)
}

func ModuleFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, moduleKey)
}

func OperationFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, operationKey)
}

func RequestPhaseFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, phaseKey)
}

func ImpersonatorIDFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, impersonatorIDKey)
}

func ImpersonatorRoleFromContext(ctx context.Context) string {
	return stringFromCtx(ctx, impersonatorRoleKey)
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

// ExtractErrorFromJSON parses a bounded JSON response body for the standard error envelope.
func ExtractErrorFromJSON(body []byte) *ErrorEnvelope {
	const maxErrorEnvelopeParse = 8 * 1024
	const maxErrorMessageLogLen = 512

	if len(body) == 0 || len(body) > maxErrorEnvelopeParse {
		return nil
	}
	var data struct {
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil
	}
	if len(data.Error) == 0 {
		return nil
	}
	code, _ := data.Error["code"].(string)
	msg, _ := data.Error["message"].(string)
	if code == "" && msg == "" {
		return nil
	}
	if len(msg) > maxErrorMessageLogLen {
		msg = msg[:maxErrorMessageLogLen] + "...[truncated]"
	}
	errorCode := 0
	switch v := data.Error["error_code"].(type) {
	case int:
		errorCode = v
	case int32:
		errorCode = int(v)
	case int64:
		errorCode = int(v)
	case float64:
		errorCode = int(v)
	}
	fields := sanitizeMap(data.Error, 0, true)
	return &ErrorEnvelope{
		Code:      code,
		Message:   msg,
		ErrorCode: errorCode,
		Details:   data.Error["details"] != nil,
		Fields:    fields,
	}
}

func stringFromCtx(ctx context.Context, key contextKey) string {
	if v, ok := ctx.Value(key).(string); ok {
		return v
	}
	return ""
}
