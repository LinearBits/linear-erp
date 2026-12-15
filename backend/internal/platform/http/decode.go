package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// MaxRequestBodyBytes is the defense-in-depth body size limit applied inside
// DecodeJSON, DecodeJSONStrict, and idempotency body draining.
const MaxRequestBodyBytes = 1 << 20 // 1 MiB

// discardResponseWriter is a no-op http.ResponseWriter used with MaxBytesReader
// so that the limit is enforced and connection teardown can proceed cleanly
// without requiring callers to thread a ResponseWriter through decode helpers.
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
	if r.Body == nil {
		return apperr.BadRequest("empty request body")
	}
	r.Body = http.MaxBytesReader(discardResponseWriter{}, r.Body, MaxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	var payload json.RawMessage
	if err := dec.Decode(&payload); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.BadRequest("empty request body")
		}
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperr.PayloadTooLarge("request body too large")
		}
		return apperr.BadRequest("invalid JSON payload")
	}
	if bytes.Equal(bytes.TrimSpace(payload), []byte("null")) {
		return apperr.BadRequest("request body must not be null")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperr.PayloadTooLarge("request body too large")
		}
		return apperr.BadRequest("invalid JSON payload")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(dst); err != nil {
		return apperr.BadRequest("invalid JSON payload")
	}
	return nil
}
