package http

import (
	"net"
	"net/http"
	"strings"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	defaultRequestTimeout = 70 * time.Second
	defaultCompressLevel  = 5
	defaultMaxBodySize    = 1 << 20 // 1 MiB
	defaultCORSMaxAge     = 86400
)

// CORSAllowedHeaders lists every request header the web app sends: a preflight
// naming one that is not listed is refused, so the request never leaves the
// browser. The edge proxy answers preflights itself; its $cors_allow_headers
// (infra/docker/config/nginx/default.conf.template) must list the same names,
// which TestCORSAllowedHeadersMatchEdgeProxy checks.
var CORSAllowedHeaders = []string{
	"Accept",
	"Authorization",
	"Content-Type",
	"Cache-Control",
	"X-API-Version",
	"X-Auth-Surface",
	"X-Requested-With",
	"X-Request-ID",
	"X-Tenant-ID",
	"X-Company-ID",
	"X-Tenant-Hint",
	"X-Connectivity-Probe",
	"X-Break-Glass",
	"X-Break-Glass-Reason",
	"X-Login-Channel",
	"X-POS-Device-Fingerprint",
	IdempotencyKeyHeader,
	"traceparent",
	"tracestate",
	"sentry-trace",
	"baggage",
}

// CORSExposedHeaders are the response headers the web app reads cross-origin.
// Retry-After times its retry after a 429; Date is compared with the device
// clock (clock-skew warning). The edge proxy's $cors_expose_headers matches it.
var CORSExposedHeaders = []string{"X-Request-ID", IdempotentReplayedHeader, "Retry-After", "Date"}

// MiddlewareConfig carries values previously hardcoded in CommonMiddleware.
type MiddlewareConfig struct {
	Embedded    bool
	CORSOrigins []string
	// RequestTimeout is the outer handler deadline for every non-WebSocket
	// request; per-route budgets (CRUDTimeout, ExportTimeout, ...) nest inside it.
	RequestTimeout           time.Duration
	MaxBodySize              int64
	IsDevelopment            bool
	DebugLogBodies           bool
	LogSuccessSampleEvery    int
	LogSlowRequestMs         int
	LogSuppressHealthMetrics bool
	HTTPTrustedProxyCount    int
	LogHTTPClientMetadata    bool
	LogTraceparentHeader     bool
	EnableHTTPSRedirect      bool
}

func CommonMiddleware(cfg MiddlewareConfig) func(http.Handler) http.Handler {
	corsOrigins := cfg.CORSOrigins
	corsProductionDenied := false
	if err := ValidateCORSOriginsForProduction(corsOrigins, cfg.IsDevelopment); err != nil {
		// Fail closed: strip all cross-origin allowance when production config is unsafe.
		corsOrigins = nil
		corsProductionDenied = true
	}
	matchOrigin := NewOriginMatcher(corsOrigins)

	return func(next http.Handler) http.Handler {
		// Build from innermost to outermost.
		// Execution order on an incoming request is the REVERSE of wrapping order here.
		// chimw.RequestID must be outermost (last wrapped) so it runs first and
		// populates the request-ID context key before RequestLoggerMiddleware and
		// RequestIDResponseMiddleware read it.
		//
		// No chimw.RealIP here: it blindly trusts X-Forwarded-For/X-Real-IP/
		// True-Client-IP and mutates r.RemoteAddr for every downstream reader,
		// which is spoofable behind any untrusted proxy (GHSA-3fxj-6jh8-hvhx).
		// AuditIPMiddleware (and the request logger/rate limiter) instead derive
		// the client IP via ClientIPWithTrustedProxies using the operator-configured
		// trusted-proxy hop count.
		handler := AuditIPMiddleware(cfg.HTTPTrustedProxyCount)(next)
		handler = RecoveryMiddleware(handler)
		// Capture handler before timeout wrapping — this is the chain from
		// Recovery → AuditIP → next (no timeout applied).
		innerHandler := handler
		requestTimeout := cfg.RequestTimeout
		if requestTimeout <= 0 {
			requestTimeout = defaultRequestTimeout
		}
		timedHandler := TimeoutMiddleware(requestTimeout)(innerHandler)
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// WebSocket connections are long-lived: a request deadline would
			// cancel the socket's context, so upgrades skip it.
			if isWebSocketUpgrade(r) {
				innerHandler.ServeHTTP(w, r)
				return
			}
			timedHandler.ServeHTTP(w, r)
		})
		handler = TracingMiddleware(handler)
		handler = RequestLoggerMiddleware(handler, RequestLoggerConfig{
			DebugLogBodies:           cfg.DebugLogBodies,
			LogSuccessSampleEvery:    cfg.LogSuccessSampleEvery,
			LogSlowRequestMs:         cfg.LogSlowRequestMs,
			LogSuppressHealthMetrics: cfg.LogSuppressHealthMetrics,
			TrustedProxyCount:        cfg.HTTPTrustedProxyCount,
			LogHTTPClientMetadata:    cfg.LogHTTPClientMetadata,
		})
		handler = RequestIDResponseMiddleware(handler)
		if !cfg.Embedded {
			handler = SecurityHeadersMiddleware(cfg.IsDevelopment)(handler)
		}
		uncompressed := handler
		compressHandler := chimw.Compress(defaultCompressLevel)(uncompressed)
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isWebSocketUpgrade(r) {
				uncompressed.ServeHTTP(w, r)
				return
			}
			compressHandler.ServeHTTP(w, r)
		})

		maxBody := cfg.MaxBodySize
		if maxBody <= 0 {
			maxBody = defaultMaxBodySize
		}
		handler = MaxBodySizeMiddleware(maxBody)(handler)

		corsOpts := cors.Options{
			AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowedHeaders:   CORSAllowedHeaders,
			ExposedHeaders:   CORSExposedHeaders,
			AllowCredentials: true,
			MaxAge:           defaultCORSMaxAge,
		}
		if corsProductionDenied {
			corsOpts.AllowOriginFunc = func(_ *http.Request, _ string) bool { return false }
		} else {
			corsOpts.AllowOriginFunc = func(_ *http.Request, origin string) bool { return matchOrigin(origin) }
		}
		handler = cors.Handler(corsOpts)(handler)

		// RequestID must be outermost: it runs first on every request, before
		// RequestLoggerMiddleware and RequestIDResponseMiddleware read GetReqID().
		handler = TraceparentContextMiddleware(cfg.LogTraceparentHeader)(handler)
		handler = chimw.RequestID(handler)
		if cfg.EnableHTTPSRedirect && !cfg.Embedded {
			handler = HTTPSRedirectMiddleware()(handler)
		}

		return handler
	}
}

// RequestIDResponseMiddleware copies the request ID from context into the
// response X-Request-ID header so callers can correlate responses with logs.
// Also sets X-API-Version for client compatibility tracking.
func RequestIDResponseMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reqID := chimw.GetReqID(r.Context()); reqID != "" {
			w.Header().Set("X-Request-ID", reqID)
		}
		w.Header().Set("X-API-Version", "v1")
		next.ServeHTTP(w, r)
	})
}

// HTTPSRedirectMiddleware redirects plain HTTP requests to HTTPS in production
// deployments behind a reverse proxy that sets X-Forwarded-Proto.
func HTTPSRedirectMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.RemoteAddr
			if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				host = h
			}
			if r.TLS != nil || !IsTrustedProxyAddr(host) {
				next.ServeHTTP(w, r)
				return
			}
			proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
			if proto == "http" {
				// Only browsers follow redirects usefully, and only for safe
				// methods: a 301 on POST/PUT/DELETE silently drops the body.
				// API callers get a hard error instead, which surfaces a
				// misconfigured edge rather than looping.
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					RespondError(w, r, apperr.Forbidden("HTTPS required"))
					return
				}
				target := "https://" + r.Host + r.URL.RequestURI()
				//nolint:gosec // G710: same-host HTTPS upgrade redirect.
				http.Redirect(w, r, target, http.StatusMovedPermanently)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeadersMiddleware sets standard security headers. HSTS and CSP are
// only added outside development to avoid interfering with local tooling.
func SecurityHeadersMiddleware(isDevelopment bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("X-XSS-Protection", "1; mode=block")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

			if !isDevelopment {
				w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
				w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			}

			next.ServeHTTP(w, r)
		})
	}
}

// uploadBodyCeiling bounds a multipart upload at the edge of the server; the
// upload handler applies the configured FILE_UPLOAD_MAX_MB inside it.
const uploadBodyCeiling = 100 * 1024 * 1024

// isFileUploadRequest reports the one route that takes a multipart body:
// POST .../files. Labelling any other request multipart/form-data must not
// raise its body limit.
func isFileUploadRequest(r *http.Request) bool {
	if r.Method != http.MethodPost || !strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/files") {
		return false
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "multipart/form-data")
}

func MaxBodySizeMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				limit := maxBytes
				if isFileUploadRequest(r) && limit < uploadBodyCeiling {
					limit = uploadBodyCeiling
				}
				r.Body = http.MaxBytesReader(w, r.Body, limit)
				if r.ContentLength > limit {
					RespondError(w, r, apperr.PayloadTooLarge("request body too large"))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireJSONContentType returns 415 Unsupported Media Type for POST/PUT/PATCH
// when Content-Type is not application/json (or application/json; charset=...).
// Mount on route groups that expect JSON bodies.
func RequireJSONContentType(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			ct := r.Header.Get("Content-Type")
			ctTrimmed := strings.TrimSpace(ct)
			if ctTrimmed == "" ||
				!strings.HasPrefix(strings.TrimSpace(strings.Split(ctTrimmed, ";")[0]), "application/json") {
				RespondError(
					w,
					r,
					apperr.UnsupportedMediaType("content_type_required: Content-Type must be application/json"),
				)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// isWebSocketUpgrade returns true when the request is a GET HTTP/1.1 WebSocket
// upgrade handshake on an actual ERP WebSocket route. Checking method and path
// prevents callers from spoofing Upgrade: websocket on ordinary API routes to
// bypass the request timeout middleware.
func isWebSocketUpgrade(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet || r.URL == nil {
		return false
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		!strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		return false
	}
	return isERPWebSocketPath(r.URL.Path)
}

func isERPWebSocketPath(path string) bool {
	switch path {
	case "/api/v1/ws", "/ws":
		return true
	}
	const interviewPrefix = "/api/v1/public/interview-canvas/"
	if strings.HasPrefix(path, interviewPrefix) && strings.HasSuffix(path, "/ws") {
		token := strings.TrimSuffix(strings.TrimPrefix(path, interviewPrefix), "/ws")
		return token != "" && !strings.Contains(token, "/")
	}
	const workflowPrefix = "/api/v1/public/workflow/tenants/"
	if strings.HasPrefix(path, workflowPrefix) {
		rest := strings.TrimPrefix(path, workflowPrefix)
		parts := strings.Split(rest, "/")
		return len(parts) == 3 && parts[0] != "" && parts[1] == "ws" && parts[2] != ""
	}
	return false
}
