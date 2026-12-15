package http

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// With DEBUG_LOG_BODIES on, the logger samples the request body. The sample
// used to drain the body through a 1 MiB cap, so a larger request (a file
// upload) reached its handler cut short.
func TestRequestLogger_BodySampleLeavesLargeBodiesIntact(t *testing.T) {
	for _, size := range []int{0, 10, maxBodyCapture, maxBodyCapture + 1, MaxRequestBodyBytes + 4096} {
		payload := bytes.Repeat([]byte("a"), size)
		var got []byte
		var readErr error
		h := RequestLoggerMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, readErr = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusNoContent)
		}), RequestLoggerConfig{DebugLogBodies: true})

		req := httptest.NewRequest(http.MethodPost, "/api/v1/files", bytes.NewReader(payload))
		h.ServeHTTP(httptest.NewRecorder(), req)

		if readErr != nil || !bytes.Equal(got, payload) {
			t.Fatalf("body of %d bytes: handler read %d bytes (err %v)", size, len(got), readErr)
		}
	}
}

func TestCaptureRequestBodySample_TruncatesTheSampleOnly(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(bytes.Repeat([]byte("b"), maxBodyCapture+10)))
	sample := captureRequestBodySample(req)
	if want := maxBodyCapture + len("...[truncated]"); len(sample) != want {
		t.Fatalf("sample length = %d, want %d", len(sample), want)
	}
}
