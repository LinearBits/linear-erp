package http

import (
	"bytes"
	"io"
	"net/http"
)

// DrainBody reads and restores the request body. Size is capped at
// MaxRequestBodyBytes to prevent DoS via large payloads.
func DrainBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	limited := http.MaxBytesReader(discardResponseWriter{}, r.Body, MaxRequestBodyBytes)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}
