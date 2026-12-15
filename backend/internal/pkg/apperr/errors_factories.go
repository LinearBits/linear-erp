package apperr

import (
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

func NotFound(entity, id string) *AppError {
	return &AppError{
		Code:      CodeNotFound,
		ErrorCode: ErrCodeNotFound,
		Message:   fmt.Sprintf("%s with id %q not found", entity, id),
		Status:    http.StatusNotFound,
	}
}

func NotFoundMsg(msg string) *AppError {
	return &AppError{
		Code:      CodeNotFound,
		ErrorCode: ErrCodeNotFound,
		Message:   msg,
		Status:    http.StatusNotFound,
	}
}

func Conflict(msg string) *AppError {
	return &AppError{
		Code:      CodeConflict,
		ErrorCode: ErrCodeConflict,
		Message:   msg,
		Status:    http.StatusConflict,
	}
}

// PreconditionFailed is a 412: the request's If-Match names a version of the
// record that is no longer the current one (someone else saved it first).
func PreconditionFailed(msg string) *AppError {
	return &AppError{
		Code:      CodeConflict,
		ErrorCode: ErrCodeConflict,
		Message:   msg,
		Status:    http.StatusPreconditionFailed,
	}
}

func Validation(msg string) *AppError {
	return &AppError{
		Code:      CodeValidation,
		ErrorCode: ErrCodeRequiredField,
		Message:   msg,
		Status:    http.StatusUnprocessableEntity,
	}
}

func BadRequest(msg string) *AppError {
	return &AppError{
		Code:      CodeBadRequest,
		ErrorCode: ErrCodeBadRequest,
		Message:   msg,
		Status:    http.StatusBadRequest,
	}
}

func MethodNotAllowed(msg string) *AppError {
	return &AppError{
		Code:      CodeMethodNotAllowed,
		ErrorCode: ErrCodeMethodNotAllowed,
		Message:   msg,
		Status:    http.StatusMethodNotAllowed,
	}
}

func UnsupportedMediaType(msg string) *AppError {
	return &AppError{
		Code:      CodeUnsupportedMediaType,
		ErrorCode: ErrCodeUnsupportedMediaType,
		Message:   msg,
		Status:    http.StatusUnsupportedMediaType,
	}
}

func PayloadTooLarge(msg string) *AppError {
	return &AppError{
		Code:      CodeBadRequest,
		ErrorCode: ErrCodeBadRequest,
		Message:   msg,
		Status:    http.StatusRequestEntityTooLarge,
	}
}

func Unauthorized(msg string) *AppError {
	return &AppError{
		Code:      CodeUnauthorized,
		ErrorCode: ErrCodeTokenInvalid,
		Message:   msg,
		Status:    http.StatusUnauthorized,
	}
}

func UnauthorizedWithCode(errCode int, msg string) *AppError {
	return &AppError{
		Code:      CodeUnauthorized,
		ErrorCode: errCode,
		Message:   msg,
		Status:    http.StatusUnauthorized,
	}
}

func Forbidden(msg string) *AppError {
	return &AppError{
		Code:      CodeForbidden,
		ErrorCode: ErrCodeForbidden,
		Message:   msg,
		Status:    http.StatusForbidden,
	}
}

func ForbiddenWithCode(errCode int, msg string) *AppError {
	return &AppError{
		Code:      CodeForbidden,
		ErrorCode: errCode,
		Message:   msg,
		Status:    http.StatusForbidden,
	}
}

func PlatformAdminWrongSurface(msg string, redirectURL string) *AppError {
	details := map[string]any{
		"auth_failure_reason": "platform_admin_surface_forbidden",
	}
	if strings.TrimSpace(redirectURL) != "" {
		details["redirect_to"] = strings.TrimSpace(redirectURL)
	}
	return ForbiddenWithCode(ErrCodePlatformAdminWrongSurface, msg).WithDetails(details)
}

func Internal(msg string, err error) *AppError {
	stack := string(debug.Stack())
	if len(stack) > 4096 {
		stack = stack[:4096]
	}
	return &AppError{
		Code:      CodeInternal,
		ErrorCode: ErrCodeInternal,
		Message:   msg,
		Status:    http.StatusInternalServerError,
		Err:       err,
		Stack:     stack,
	}
}

func RateLimited(msg string) *AppError {
	return &AppError{
		Code:      CodeRateLimited,
		ErrorCode: ErrCodeRateLimited,
		Message:   msg,
		Status:    http.StatusTooManyRequests,
	}
}

func NotImplemented(feature string) *AppError {
	return &AppError{
		Code:      CodeNotImplemented,
		ErrorCode: ErrCodeNotImplemented,
		Message:   fmt.Sprintf("%s is not implemented yet", feature),
		Status:    http.StatusNotImplemented,
	}
}

// ServiceUnavailable returns 503 for dependency misconfiguration (e.g. Redis required for idempotency).
func ServiceUnavailable(msg string) *AppError {
	return &AppError{
		Code:      CodeServiceUnavailable,
		ErrorCode: ErrCodeServiceUnavailable,
		Message:   msg,
		Status:    http.StatusServiceUnavailable,
	}
}

func Wrap(msg string, err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		message := msg + ": " + appErr.Message
		if IsClientStatus(appErr) {
			// The person reads this one: "create product: …" is the
			// handler's own context, which belongs in the log, not the toast.
			message = appErr.Message
		}
		return &AppError{
			Code:      appErr.Code,
			ErrorCode: appErr.ErrorCode,
			Message:   message,
			Details:   appErr.Details,
			Status:    appErr.Status,
			Err:       appErr.Err,
		}
	}
	if normalized := NormalizeDBError(err); normalized != nil {
		// Keep the handler context (e.g. "filter Product") while preserving a useful DB hint.
		dbMsg := strings.TrimSpace(normalized.Message)
		if dbMsg == "" || dbMsg == "database error" {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code != "" {
				normalized.Message = fmt.Sprintf("%s (PostgreSQL %s)", msg, pgErr.Code)
			} else {
				normalized.Message = msg
			}
		} else if !IsClientStatus(normalized) {
			normalized.Message = msg + ": " + dbMsg
		}
		return normalized
	}
	// Non-pg errors (or pg errors not mapped in mapPgError) were losing all detail: API showed only msg.
	return Internal(appendSanitizedErrDetail(msg, err), err)
}

const maxInternalErrDetailLen = 320
