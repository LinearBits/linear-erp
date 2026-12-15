package service

import (
	"io"
	"net/http"
)

// flushStreamWriter pushes buffered export bytes to clients (chunked HTTP) when supported.
func flushStreamWriter(w io.Writer) {
	if bw, ok := w.(interface{ Flush() error }); ok {
		_ = bw.Flush()
	}
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}
