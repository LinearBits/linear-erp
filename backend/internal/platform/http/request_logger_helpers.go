package http

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func redactSensitive(body string) string {
	return logging.RedactString(body)
}

func routePattern(r *http.Request) string {
	if pattern := matchedRoutePattern(r); pattern != "" {
		return pattern
	}
	return r.URL.Path
}

// loggedPath is the request's path without what its route calls a secret: such
// an address opens or spends something for whoever holds it.
func loggedPath(r *http.Request) string {
	path := r.URL.Path
	rc := chi.RouteContext(r.Context())
	if rc == nil {
		return path
	}
	for i, key := range rc.URLParams.Keys {
		switch key {
		case "secret", "token", "code":
			if value := rc.URLParams.Values[i]; value != "" {
				path = strings.ReplaceAll(path, value, "[redacted]")
			}
		}
	}
	return path
}

func matchedRoutePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}

func sanitizeQueryString(values url.Values) string {
	if len(values) == 0 {
		return ""
	}
	safe := url.Values{}
	for k, vals := range values {
		lowerK := strings.ToLower(k)
		if isSensitiveKey(lowerK) {
			safe.Set(k, "[redacted]")
			continue
		}
		for _, v := range vals {
			if len(v) > 128 {
				v = v[:128] + "...[truncated]"
			}
			safe.Add(k, v)
		}
	}
	return safe.Encode()
}

func isSensitiveKey(k string) bool {
	if logging.IsSensitiveKey(k) {
		return true
	}
	for _, token := range sensitiveQueryKeys {
		if strings.Contains(k, token) {
			return true
		}
	}
	return false
}

func shouldCaptureBody(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// captureRequestBodySample reads the first maxBodyCapture bytes of the body
// for the debug log and puts them back in front of the rest. It must not drain
// the body: a drain capped at MaxRequestBodyBytes cut every larger request
// (file uploads) short for the handler.
func captureRequestBodySample(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	head := make([]byte, maxBodyCapture+1)
	n, _ := io.ReadFull(r.Body, head)
	head = head[:n]
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), r.Body), r.Body}

	sampleBytes := head
	truncated := len(head) > maxBodyCapture
	if truncated {
		sampleBytes = head[:maxBodyCapture]
	}
	redacted := redactSensitive(string(sampleBytes))
	if truncated {
		redacted += "...[truncated]"
	}
	return redacted
}

func responseCaptureAttrs(rec *responseBodyRecorder, responseSize int) []slog.Attr {
	attrs := []slog.Attr{
		slog.Int64("response_size_bytes", int64(responseSize)),
		slog.Int64("bytes", int64(responseSize)),
		slog.String("bytes_bucket", logging.BucketBytes(responseSize)),
	}
	if rec.body != nil {
		attrs = append(attrs, slog.Int64("response_capture_bytes", int64(rec.body.Len())))
	}
	if rec.truncated && rec.body != nil {
		attrs = append(attrs, slog.Bool("response_capture_truncated", true))
	}
	return attrs
}

func requestIdentityAttrs(requestCtx context.Context, fallbackCtx context.Context) []slog.Attr {
	tenantID, companyID, userID := logging.RequestIdentityFromLogExtras(requestCtx)
	if tenantID == "" {
		tenantID = logging.TenantIDFromContext(fallbackCtx)
	}
	if companyID == "" {
		companyID = logging.CompanyIDFromContext(fallbackCtx)
	}
	if userID == "" {
		userID = logging.UserIDFromContext(fallbackCtx)
	}

	attrs := make([]slog.Attr, 0, 3)
	if tenantID != "" {
		attrs = append(attrs, slog.String("tenant_id", tenantID))
	}
	if companyID != "" {
		attrs = append(attrs, slog.String("company_id", companyID))
	}
	if userID != "" {
		attrs = append(attrs, slog.String("user_id", userID))
	}
	return attrs
}

func isNoisyRoute(route string, enabled bool) bool {
	if !enabled {
		return false
	}
	switch route {
	case "/healthz", "/health", "/api/health", "/readyz", "/startupz", "/metrics":
		return true
	case "/api/v1/public/system/web-vitals", "/api/v1/system/web-vitals",
		"/api/v1/auth/permission-revision", "auth:permission-revision",
		"/api/v1/ws", "/ws":
		return true
	default:
		// CompactRoute forms (e.g. system:web-vitals) and chi patterns.
		if strings.Contains(route, "web-vitals") ||
			strings.Contains(route, "permission-revision") {
			return true
		}
		return false
	}
}

// responseBodyRecorder wraps http.ResponseWriter to capture response body.
type responseBodyRecorder struct {
	http.ResponseWriter
	body         *bytes.Buffer
	maxCapture   int
	truncated    bool
	statusCode   int
	captureDebug bool
}

func (r *responseBodyRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *responseBodyRecorder) Write(b []byte) (int, error) {
	statusCode := r.statusCode
	if statusCode == 0 {
		statusCode = http.StatusOK
	}
	shouldCapture := r.captureDebug || statusCode >= http.StatusBadRequest
	effectiveMax := r.maxCapture
	if !shouldCapture && statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices {
		ct := strings.ToLower(strings.TrimSpace(r.Header().Get("Content-Type")))
		if strings.HasPrefix(ct, "application/json") || strings.Contains(ct, "+json") {
			shouldCapture = true
			if effectiveMax > maxJSON2xxPeekCapture {
				effectiveMax = maxJSON2xxPeekCapture
			}
		}
	}
	if shouldCapture && !r.truncated && effectiveMax > 0 {
		if r.body == nil {
			r.body = bufferPool.Get().(*bytes.Buffer)
			r.body.Reset()
		}
		remaining := effectiveMax - r.body.Len()
		if remaining > 0 {
			if len(b) <= remaining {
				r.body.Write(b)
			} else {
				r.body.Write(b[:remaining])
				r.truncated = true
			}
		} else {
			r.truncated = true
		}
	}
	return r.ResponseWriter.Write(b)
}

// Hijack implements http.Hijacker so WebSocket upgrades work through the
// logging middleware. Delegates to the underlying ResponseWriter.
func (r *responseBodyRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := r.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("upstream ResponseWriter does not implement http.Hijacker")
}

// Flush implements http.Flusher for streaming responses.
func (r *responseBodyRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap returns the underlying ResponseWriter so middleware.NewWrapResponseWriter
// can discover interfaces (Hijacker, Flusher, etc.) via recursive unwrapping.
func (r *responseBodyRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// parseErrorEnvelope is removed in favor of logging.ExtractErrorFromJSON
