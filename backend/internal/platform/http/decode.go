package http

import (
	"errors"
	"net/http"

	sharedhttputil "github.com/LinearBits/linear-bits/shared/httputil"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// MaxRequestBodyBytes is the defense-in-depth body size limit applied inside
// DecodeJSON, DecodeJSONStrict, and idempotency body draining.
const MaxRequestBodyBytes = 1 << 20 // matches sharedhttputil.DefaultMaxJSONBodyBytes (1 MiB)

type discardResponseWriter struct{}

func (discardResponseWriter) Header() http.Header         { return http.Header{} }
func (discardResponseWriter) Write(b []byte) (int, error) { return len(b), nil }
func (discardResponseWriter) WriteHeader(int)             {}

// DecodeJSON reads a JSON request body into dst and returns a user-friendly
// AppError on failure. Handlers can call this instead of repeating the
// decode-then-check-error pattern.
//
// A 1 MiB MaxBytesReader is applied as defense-in-depth even when upstream
// middleware already imposes a limit, so routes mounted outside the standard
// middleware chain are protected as well.
func DecodeJSON(r *http.Request, dst any) error {
	return decodeJSON(r, dst, false)
}

// DecodeJSONStrict is like DecodeJSON but rejects unknown fields and trailing
// tokens, ensuring the payload is a single well-formed JSON object.
//
// A 1 MiB MaxBytesReader is applied as defense-in-depth (see DecodeJSON).
func DecodeJSONStrict(r *http.Request, dst any) error {
	return decodeJSON(r, dst, true)
}

func decodeJSON(r *http.Request, dst any, strict bool) error {
	err := sharedhttputil.DecodeJSONInto(nil, r, dst, MaxRequestBodyBytes, strict)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sharedhttputil.ErrEmptyBody):
		return apperr.BadRequest("empty request body")
	case errors.Is(err, sharedhttputil.ErrNullBody):
		return apperr.BadRequest("request body must not be null")
	case errors.Is(err, sharedhttputil.ErrRequestTooLarge):
		return apperr.PayloadTooLarge("request body too large")
	default:
		return apperr.BadRequest("invalid JSON payload")
	}
}
