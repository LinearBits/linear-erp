package apperr

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

var loggingEventKey = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)+$`)

// isLoggingEventKey tells the name of a log event ("server.boot.failed") from
// words for a person, which may be one word and a full stop ("Closed.").
func isLoggingEventKey(msg string) bool {
	return loggingEventKey.MatchString(strings.TrimSpace(msg))
}

func HTTPStatus(err error) int {
	if errors.Is(err, context.Canceled) {
		// Non-standard but widely used status for client-aborted requests.
		return 499
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Status
	}
	return http.StatusInternalServerError
}

func ToCode(err error) Code {
	if errors.Is(err, context.Canceled) {
		return CodeBadRequest
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return CodeInternal
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return CodeInternal
}

func ToErrorCode(err error) int {
	if errors.Is(err, context.Canceled) {
		return ErrCodeBadRequest
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrCodeServiceTimeout
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.ErrorCode
	}
	return ErrCodeInternal
}

func ClientMessage(err error) string {
	if errors.Is(err, context.Canceled) {
		return "request_canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request_timeout"
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		if isLoggingEventKey(appErr.Message) {
			return "operation_failed"
		}
		return appErr.Message
	}
	return "operation_failed"
}

func ToHTTPError(err error) error {
	if err == nil {
		return nil
	}
	var app *AppError
	if errors.As(err, &app) {
		return err
	}
	return Wrap("request failed", err)
}

func IsNotFound(err error) bool { return ToCode(err) == CodeNotFound }

func IsConflict(err error) bool { return ToCode(err) == CodeConflict }

// IsForbidden reports a 403 authorization failure, including a company scope mismatch.
func IsForbidden(err error) bool {
	code := ToCode(err)
	return code == CodeForbidden || code == CodeCompanyScopeMismatch
}

// IsBadRequest reports whether err is a client-caused validation error
// (CodeBadRequest or CodeValidation). Callers use this to avoid wrapping
// client input errors as internal (500) errors via LogInfraError.
func IsBadRequest(err error) bool {
	code := ToCode(err)
	return code == CodeBadRequest || code == CodeValidation
}

// IsClientStatus reports whether err is an AppError the caller should see as-is:
// validation, not found, conflict, forbidden, or bad request. Context cancellation
// is not a client status; ToCode maps that to bad request, and this helper does not.
func IsClientStatus(err error) bool {
	var ae *AppError
	if !errors.As(err, &ae) {
		return false
	}
	switch ae.Code {
	case CodeValidation, CodeNotFound, CodeConflict, CodeForbidden, CodeCompanyScopeMismatch, CodeBadRequest:
		return true
	default:
		return false
	}
}
