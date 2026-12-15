package apperr

import "net/http"

const (
	// CodeCompanyScopeMismatch means the company workspace the request asked for
	// (X-Company-ID header, /c/{companyID} URL scope, or a body company_id that
	// disagrees with the token) is not the caller's valid company scope. Clients
	// re-scope their workspace on it; per-resource denials stay CodeForbidden.
	CodeCompanyScopeMismatch Code = "company_scope_mismatch"
	// CodeIdempotencyInProgress: an Idempotency-Key repeat arrived while the
	// first request with that key is still executing.
	CodeIdempotencyInProgress Code = "idempotency_request_in_progress"
	// CodeIdempotencyKeyReused: an Idempotency-Key was reused with a different
	// request body.
	CodeIdempotencyKeyReused Code = "idempotency_key_reused"
)

const (
	ErrCodeCompanyScopeMismatch  = 1111
	ErrCodeIdempotencyKeyReused  = 2005
	ErrCodeIdempotencyInProgress = 3005
)

// CompanyScopeMismatch returns 403 company_scope_mismatch.
func CompanyScopeMismatch(msg string) *AppError {
	return &AppError{
		Code:      CodeCompanyScopeMismatch,
		ErrorCode: ErrCodeCompanyScopeMismatch,
		Message:   msg,
		Status:    http.StatusForbidden,
	}
}

// IdempotencyInProgress returns 409 idempotency_request_in_progress.
func IdempotencyInProgress() *AppError {
	return &AppError{
		Code:      CodeIdempotencyInProgress,
		ErrorCode: ErrCodeIdempotencyInProgress,
		Message:   "a request with this Idempotency-Key is still being processed; retry shortly",
		Status:    http.StatusConflict,
	}
}

// IdempotencyKeyReused returns 422 idempotency_key_reused.
func IdempotencyKeyReused() *AppError {
	return &AppError{
		Code:      CodeIdempotencyKeyReused,
		ErrorCode: ErrCodeIdempotencyKeyReused,
		Message:   "this Idempotency-Key was already used with a different request body",
		Status:    http.StatusUnprocessableEntity,
	}
}
