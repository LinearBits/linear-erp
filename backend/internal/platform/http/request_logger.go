package http

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	maxBodyCapture         = 4 * 1024  // capture first 4 KB of request body when DebugLogBodies is true
	maxResponseBodyCapture = 16 * 1024 // cap captured response body for log parsing/sizing
	// maxJSON2xxPeekCapture limits how much of a JSON 2xx response we buffer to detect in-body errors
	// (standard error envelope, success=false payloads, context.message) without logging full bodies.
	maxJSON2xxPeekCapture = 8 * 1024
)

var sensitiveQueryKeys = []string{
	"token",
	"secret",
	"password",
	"authorization",
	"apikey",
	"api_key",
	"access_token",
	"refresh_token",
}

var bufferPool = sync.Pool{
	New: func() any {
		return new(bytes.Buffer)
	},
}

type RequestLoggerConfig struct {
	DebugLogBodies           bool
	LogSlowRequestMs         int
	LogSuccessSampleEvery    int
	LogSuppressHealthMetrics bool
	TrustedProxyCount        int
	LogHTTPClientMetadata    bool
}

// RequestLoggerMiddleware logs method, path, status, duration. When debugLogBodies is true,
// also logs a truncated, redacted sample of the request body for non-GET requests.
// Default off (debugLogBodies=false); set DEBUG_LOG_BODIES=true only for debugging.
func RequestLoggerMiddleware(next http.Handler, cfg RequestLoggerConfig) http.Handler {
	slowThreshold := 1500 * time.Millisecond
	if cfg.LogSlowRequestMs > 0 {
		slowThreshold = time.Duration(cfg.LogSlowRequestMs) * time.Millisecond
	}
	successSampleEvery := cfg.LogSuccessSampleEvery
	if successSampleEvery <= 0 {
		successSampleEvery = 1
	}
	noisySuppression := cfg.LogSuppressHealthMetrics

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		// Wrap response writer; response body capture is lazy and only enabled for
		// debug mode or error responses.
		responseRecorder := &responseBodyRecorder{
			ResponseWriter: w,
			body:           nil,
			maxCapture:     maxResponseBodyCapture,
			captureDebug:   cfg.DebugLogBodies,
		}
		ww := middleware.NewWrapResponseWriter(responseRecorder, r.ProtoMajor)

		reqID := middleware.GetReqID(r.Context())
		ctx := logging.WithRequestID(r.Context(), reqID)
		ctx = logging.WithRequestPhase(ctx, logging.PhaseIngress)
		extras := &logging.LogExtras{}
		ctx = logging.WithRequestLogExtras(ctx, extras)
		r = r.WithContext(ctx)

		routePath := routePattern(r)
		compRoute := logging.CompactRoute(routePath)

		// Ingress start events are redundant with http.request.completed (which
		// carries method/route/status/duration). Keep body samples only when
		// DEBUG_LOG_BODIES is on; file/OTLP still get the completion envelope.

		if cfg.DebugLogBodies && shouldCaptureBody(r.Method) {
			if sample := captureRequestBodySample(r); sample != "" {
				logging.InfraEvent(
					ctx, slog.LevelDebug, "http.request.body_sampled",
					slog.String("method", r.Method),
					slog.String("route", compRoute),
					slog.Int("request_body_capture_bytes", len(sample)),
					slog.String("request_body_sample", sample),
				)
			}
		}

		defer func() {
			// Only now is it known which part of the address is a secret.
			routePath := loggedPath(r)
			duration := time.Since(start)
			slowEarly := duration >= slowThreshold
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			ctxOut := logging.WithRequestPhase(r.Context(), logging.PhaseEgress)

			// Essential fields: method, route, status, status_family, duration, latency_ms.
			// latency_ms is a numeric field for analytics systems that do not parse Go Duration format.
			latencyMs := duration.Milliseconds()
			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("route", routePath),
				slog.String("path", routePath),
				slog.Int("status", status),
				slog.String("status_family", logging.StatusFamily(status)),
				slog.Duration("duration", duration),
				slog.Int64("latency_ms", latencyMs),
				slog.String("latency_bucket", logging.LatencyBucketMS(latencyMs)),
			}

			responseSize := ww.BytesWritten()
			attrs = append(attrs, responseCaptureAttrs(responseRecorder, responseSize)...)
			attrs = append(attrs, requestIdentityAttrs(r.Context(), ctxOut)...)

			// Add op for entity REST handlers and functions (compact, clear logs)
			entity, action := logging.GetRequestLogExtras(r.Context())
			if entity != "" && action != "" {
				attrs = append(attrs, slog.String("op", entity+"."+action))
				// When op identifies target, use compact route only (no long path)
				attrs[1] = slog.String("route", logging.CompactRoute(routePath))
			} else {
				attrs[1] = slog.String("route", logging.CompactRoute(routePath))
			}

			if rid, idem := logging.RequestResourceFromLogExtras(r.Context()); rid != "" || idem != "" {
				if rid != "" {
					attrs = append(attrs, slog.String("resource_id", rid))
				}
				if idem != "" {
					attrs = append(attrs, slog.String("idempotency_key_fp", logging.EventID(idem)))
				}
			}

			if responseRecorder.body != nil {
				defer func() {
					responseRecorder.body.Reset()
					bufferPool.Put(responseRecorder.body)
				}()
			}

			ip, depth := clientIPFromRequest(r, cfg.TrustedProxyCount)
			if ip != "" {
				attrs = append(attrs, slog.String("client_ip", ip))
			}
			if depth > 0 {
				attrs = append(attrs, slog.Int("forwarded_for_chain_len", depth))
			}

			if cfg.LogHTTPClientMetadata && (status >= 400 || slowEarly) {
				attrs = append(attrs, userAgentAttrs(r.Header.Get("User-Agent"))...)
			}

			if status == http.StatusBadRequest || status == http.StatusNotAcceptable ||
				status == http.StatusUnsupportedMediaType {
				if ct := truncateHeaderForLog(r.Header.Get("Content-Type")); ct != "" {
					attrs = append(attrs, slog.String("request_content_type", ct))
				}
				if acc := truncateHeaderForLog(r.Header.Get("Accept")); acc != "" {
					attrs = append(attrs, slog.String("accept_header", acc))
				}
			}

			level := slog.LevelInfo
			msg := "req"
			var parsedError *logging.ErrorEnvelope
			var parsed2xxSemantic *logging.TwoXXSemanticErr

			// Enrich 4xx/5xx logs with failure context for AI and human triage
			if status >= 400 {
				if q := sanitizeQueryString(r.URL.Query()); q != "" {
					attrs = append(attrs, slog.String("query", q))
				}
				// failure_location: where the error occurred (op or route pattern)
				failureLoc := routePath
				if entity, action := logging.GetRequestLogExtras(r.Context()); entity != "" && action != "" {
					failureLoc = entity + "." + action
				}
				attrs = append(attrs, slog.String(logging.FieldFailureLocation, failureLoc))
				// Parse error envelope from response body for additional context
				if !responseRecorder.truncated && responseRecorder.body != nil {
					if env := logging.ExtractErrorFromJSON(responseRecorder.body.Bytes()); env != nil {
						parsedError = env
						attrs = append(
							attrs,
							slog.String("error_type", env.Code),
							slog.String("error_message", env.Message),
							slog.Int("error_code", env.ErrorCode),
							slog.Bool("error_details_present", env.Details),
							slog.Any("error_fields", env.Fields),
						)
					}
				}
			}

			// 2xx JSON may still carry business failures (e.g. data.success=false, misplaced error envelope).
			if status < http.StatusBadRequest && !responseRecorder.truncated && responseRecorder.body != nil {
				ct := strings.ToLower(strings.TrimSpace(responseRecorder.Header().Get("Content-Type")))
				if strings.HasPrefix(ct, "application/json") || strings.Contains(ct, "+json") {
					if sem := logging.Inspect2xxJSONSemanticError(responseRecorder.body.Bytes()); sem != nil &&
						sem.Summary != "" {
						parsed2xxSemantic = sem
						attrs = append(attrs, slog.String("embedded_error_summary", sem.Summary))
						if sem.Standard != nil {
							attrs = append(
								attrs,
								slog.String("error_type", sem.Standard.Code),
								slog.String("error_message", sem.Standard.Message),
								slog.Int("error_code", sem.Standard.ErrorCode),
								slog.Bool("error_details_present", sem.Standard.Details),
								slog.Any("error_fields", sem.Standard.Fields),
							)
						}
					}
				}
			}

			if status >= 500 {
				observability.RecordHTTPServerError(routePath)
				level = slog.LevelError
				msg = "5xx"
				attrs = append(
					attrs,
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
					slog.Bool(
						logging.FieldRetryable,
						status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout,
					),
				)
			} else if status >= 400 {
				level = slog.LevelWarn
				msg = "4xx"
				attrs = append(
					attrs,
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
					slog.Bool(logging.FieldRetryable, status == http.StatusTooManyRequests || status == http.StatusRequestTimeout),
				)
				// 499 request_canceled is expected when clients abort in-flight requests
				// during navigation/filter churn; down-level to reduce noisy warning logs.
				if status == 499 || (parsedError != nil && (parsedError.Message == "request_canceled" || parsedError.Code == "request_canceled")) {
					level = slog.LevelInfo
					msg = "4xx_client_aborted"
				}
			} else {
				attrs = append(attrs, slog.Bool(logging.FieldRetryable, false))
				if parsed2xxSemantic != nil {
					attrs = append(attrs, slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)))
					if level < slog.LevelWarn {
						level = slog.LevelWarn
					}
					if msg == "req" {
						msg = "2xx_embedded_error"
					}
				}
			}

			if status < 400 && successSampleEvery > 1 && parsed2xxSemantic == nil {
				hashID := logging.EventID(routePath, r.Method, logging.StatusFamily(status))
				if !logging.ShouldSampleError(hashID, successSampleEvery) {
					return
				}
			}
			if duration >= slowThreshold {
				attrs = append(attrs, slog.Bool("slow_request", true))
				if level < slog.LevelWarn {
					level = slog.LevelWarn
					msg = "slow"
				}
			}
			if isNoisyRoute(routePath, noisySuppression) && status < 400 {
				return
			}
			attrs = append(attrs, slog.String("http_outcome", msg))
			// Ensure trace_id/span_id are explicitly in the record for easier correlation
			// if the handler chain didn't already merge them via contextAttrsHandler.
			if ts := logging.TraceIDFromContext(ctxOut); ts != "" {
				attrs = append(attrs, slog.String("trace_id", ts))
			}

			logging.InfraEvent(ctxOut, level, "http.request.completed", attrs...)
		}()

		next.ServeHTTP(ww, r)
	})
}
