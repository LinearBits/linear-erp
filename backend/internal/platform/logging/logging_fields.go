package logging

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strconv"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	PhaseIngress = "ingress"
	PhaseHandler = "handler"
	PhaseRepo    = "repo"
	PhaseEgress  = "egress"
)

// Shared structured log field keys used across handlers/services/repositories.
const (
	FieldEvent           = "event"
	FieldEventCategory   = "event_category"
	FieldSeverity        = "severity"
	FieldFailureLocation = "failure_location"
	FieldFailureStep     = "failure_step"
	FieldFailureReason   = "failure_reason"
	FieldErrorKind       = "error_kind"
	FieldRetryable       = "retryable"
	FieldSecurity        = "security"
	FieldAudit           = "audit"
)

type ErrorKind string

const (
	ErrorKindClient    ErrorKind = "client"
	ErrorKindDomain    ErrorKind = "domain"
	ErrorKindInfra     ErrorKind = "infra"
	ErrorKindTransient ErrorKind = "transient"
	ErrorKindFatal     ErrorKind = "fatal"
)

func EventID(parts ...string) string {
	if len(parts) == 0 {
		return ""
	}
	h := sha256.New() // non-crypto id hash for log grouping
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// FailureAttrs appends normalized failure context to attrs.
func FailureAttrs(location, step, reason string, attrs ...slog.Attr) []slog.Attr {
	if location != "" {
		attrs = append(attrs, slog.String(FieldFailureLocation, location))
	}
	if step != "" {
		attrs = append(attrs, slog.String(FieldFailureStep, step))
	}
	if reason != "" {
		attrs = append(attrs, slog.String(FieldFailureReason, reason))
	}
	return attrs
}

// ErrorAttr sanitizes error text under a shared key.
func ErrorAttr(err error) slog.Attr {
	if err == nil {
		return slog.String("error", "")
	}
	// If it's an AppError with a stack trace, we could potentially extract a fingerprint here.
	// For now, we redact and return.
	return slog.String("error", RedactString(err.Error()))
}

// ErrorWithStackAttr is like ErrorAttr but specifically intended for infra/internal errors
// where we want to include a stack fingerprint if available.
func ErrorWithStackAttr(err error, stack string) []slog.Attr {
	attrs := []slog.Attr{ErrorAttr(err)}
	if stack != "" {
		sum := sha256.Sum256([]byte(stack))
		attrs = append(attrs, slog.String("stack_sig", hex.EncodeToString(sum[:8])))
	}
	return attrs
}

// CallerLocation returns "file:line" for the requested caller depth.
func CallerLocation(skip int) string {
	_, file, line, ok := runtime.Caller(skip)
	if !ok {
		return ""
	}
	if idx := strings.LastIndexByte(file, '/'); idx >= 0 && idx+1 < len(file) {
		file = file[idx+1:]
	}
	return fmt.Sprintf("%s:%d", file, line)
}

func NormalizeSeverity(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warn"
	case level >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

// IsContextCanceled reports whether err (or any error in its chain) is a
// context.Canceled / context.DeadlineExceeded — i.e. a client-abort or
// timeout rather than an infrastructure failure.
func IsContextCanceled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// InfraLevel is info for a canceled or timed-out context and error otherwise.
func InfraLevel(err error) slog.Level {
	if IsContextCanceled(err) {
		return slog.LevelInfo
	}
	return slog.LevelError
}

func ClassifyDBError(err error) ErrorKind {
	if err == nil {
		return ""
	}
	if IsContextCanceled(err) {
		return ErrorKindTransient
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "deadlock"):
		return ErrorKindTransient
	case strings.Contains(lower, "timeout"), strings.Contains(lower, "context deadline exceeded"):
		return ErrorKindTransient
	case strings.Contains(lower, "canceling statement"), strings.Contains(lower, "cancelled"):
		return ErrorKindTransient
	case strings.Contains(lower, "context canceled"):
		return ErrorKindTransient
	default:
		return ErrorKindInfra
	}
}

// LogInfraErrorAndReturn logs a structured infrastructure error event and
// preserves classified application errors; unclassified failures become internal errors.
//
// Client-abort (context.Canceled / DeadlineExceeded) errors are logged at
// info level instead of error to avoid noisy log spam when the frontend
// cancels in-flight requests.
func LogInfraErrorAndReturn(ctx context.Context, event, location, step string, err error) error {
	if err == nil {
		return nil
	}
	var appErr *apperr.AppError
	classified := errors.As(err, &appErr)
	level := slog.LevelError
	kind := ClassifyDBError(err)
	if classified && appErr.Status < 500 {
		level = slog.LevelWarn
		kind = ErrorKindDomain
	}
	if IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	InfraEvent(
		ctx, level, event,
		ErrorAttr(err),
		slog.String(FieldFailureLocation, location),
		slog.String(FieldFailureStep, step),
		slog.String(FieldErrorKind, string(kind)),
	)
	if classified {
		return err
	}
	return apperr.Internal(event, err)
}

// LogInfraFailure records an infrastructure error at error level.
// It does not wrap err and does not downgrade canceled requests.
func LogInfraFailure(ctx context.Context, event, location, step string, err error) {
	InfraEvent(
		ctx, slog.LevelError, event,
		ErrorAttr(err),
		slog.String(FieldFailureLocation, location),
		slog.String(FieldFailureStep, step),
	)
}

// LogErrorEvent records an error event with no extra attributes.
// It does not wrap err and does not downgrade canceled requests.
func LogErrorEvent(ctx context.Context, event string, err error) {
	InfraEvent(ctx, slog.LevelError, event, ErrorAttr(err))
}

// LogInfraWarning records an infrastructure warning at warn level.
// It does not wrap err and does not add extra attributes.
func LogInfraWarning(ctx context.Context, event, location, step string, err error) {
	InfraEvent(
		ctx, slog.LevelWarn, event,
		ErrorAttr(err),
		slog.String(FieldFailureLocation, location),
		slog.String(FieldFailureStep, step),
	)
}

// LogModuleInfraError logs a module service failure and returns err unchanged.
// Canceled requests are logged at info. The failure location is module+".service".
func LogModuleInfraError(ctx context.Context, module, event, operation, step string, err error, attrs ...slog.Attr) error {
	level := slog.LevelError
	if IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	all := []slog.Attr{
		ErrorAttr(err),
		slog.String(FieldFailureLocation, module+".service"),
		slog.String(FieldFailureStep, step),
		slog.String(FieldErrorKind, string(ClassifyDBError(err))),
		slog.String("module", module),
		slog.String("operation", operation),
	}
	all = append(all, attrs...)
	InfraEvent(ctx, level, event, all...)
	return err
}

// LogAndReturn logs a structured error (Error for infra, Warn for domain/validation)
// and returns the appropriately wrapped error. It automatically captures the
// file:line of the caller.
func LogAndReturn(ctx context.Context, msg string, err error) error {
	if err == nil {
		return nil
	}

	location := CallerLocation(2)
	returned := err
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		// A classified database refusal (duplicate, still referenced, required,
		// too long...) is shown to the user as it is: msg is a log event name
		// ("crud.create.failed"), not words for the user.
		if dbErr := apperr.NormalizeDBError(err); dbErr != nil && dbErr.Code != apperr.CodeInternal {
			returned = dbErr
		} else {
			returned = apperr.Wrap(msg, err)
		}
		_ = errors.As(returned, &appErr)
	}

	level := slog.LevelWarn
	kind := ErrorKindDomain
	if appErr == nil || appErr.Code == apperr.CodeInternal {
		level = slog.LevelError
		kind = ErrorKindInfra
	}
	InfraEvent(
		ctx, level, msg,
		ErrorAttr(returned),
		slog.String(FieldFailureLocation, location),
		slog.String(FieldErrorKind, string(kind)),
	)
	return returned
}

// LogDomainErrorAndReturn logs a structured domain error event (at Warn level)
// and returns the provided error.
func LogDomainErrorAndReturn(ctx context.Context, event, location, step string, err error) error {
	InfraEvent(
		ctx, slog.LevelWarn, event,
		ErrorAttr(err),
		slog.String(FieldFailureLocation, location),
		slog.String(FieldFailureStep, step),
		slog.String(FieldErrorKind, string(ErrorKindDomain)),
	)
	return err
}

// LogSecurityEvent logs a structured event related to security (auth, access control).
func LogSecurityEvent(ctx context.Context, level slog.Level, event, reason string, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String(FieldSecurity, "true"),
		slog.String(FieldFailureReason, reason),
	}, attrs...)
	InfraEvent(ctx, level, event, all...)
}

// LogAuditTrail logs a significant business event for audit purposes.
func LogAuditTrail(ctx context.Context, event, entity, entityID, action string, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String(FieldAudit, "true"),
		slog.String("audit_entity", entity),
		slog.String("audit_entity_id", entityID),
		slog.String("audit_action", action),
	}, attrs...)
	DomainEvent(ctx, event, all...)
}

func BucketBytes(size int) string {
	switch {
	case size <= 1024:
		return "0-1kb"
	case size <= 10*1024:
		return "1-10kb"
	case size <= 100*1024:
		return "10-100kb"
	default:
		return "100kb+"
	}
}

func StatusFamily(status int) string {
	if status <= 0 {
		return "unknown"
	}
	return strconv.Itoa(status/100) + "xx"
}

// LatencyBucketMS returns a coarse bucket label for HTTP or handler latency (milliseconds).
func LatencyBucketMS(ms int64) string {
	switch {
	case ms < 10:
		return "lt_10ms"
	case ms < 50:
		return "10_50ms"
	case ms < 200:
		return "50_200ms"
	case ms < 1000:
		return "200_1s"
	default:
		return "gt_1s"
	}
}
