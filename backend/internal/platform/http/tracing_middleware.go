package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// TracingMiddleware extracts inbound trace context and creates a request span.
func TracingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := middleware.GetReqID(r.Context())
		ctx := logging.WithRequestID(r.Context(), reqID)
		ctx = logging.WithRequestPhase(ctx, logging.PhaseIngress)
		ctx = observability.ExtractTraceContext(ctx, r.Header)
		ctx, sentryTransaction := observability.StartSentryHTTPTransaction(ctx, r)

		route := r.URL.Path
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			route = rc.RoutePattern()
		}
		spanName := r.Method + " " + route
		started := time.Now()
		ctx, span := observability.StartHTTPSpan(ctx, spanName, r)
		restoreStdlibLogCtx := logging.PushStdlibLogContext(ctx)
		defer restoreStdlibLogCtx()

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		req := r.WithContext(ctx)
		next.ServeHTTP(ww, req)
		finalCtx := req.Context()

		// TracingMiddleware runs at the router root, BEFORE chi matches a route,
		// so RoutePattern() is empty at span creation and spanName falls back to
		// the concrete URL path (high-cardinality: every UUID becomes a unique
		// span). After ServeHTTP, chi has resolved the pattern on the request
		// context, so rename the span to use it and record http.route.
		resolvedRoute := ""
		if rc := chi.RouteContext(finalCtx); rc != nil {
			if pattern := rc.RoutePattern(); pattern != "" {
				resolvedRoute = pattern
				span.SetName(r.Method + " " + pattern)
				span.SetAttributes(attribute.String("http.route", pattern))
			}
		}
		// The span was started with the address as it came. Now that the route
		// is known, the part of it that is a secret is taken out again.
		if shown := loggedPath(req); shown != r.URL.Path {
			span.SetAttributes(attribute.String("http.target", shown))
		}
		tenantID, companyID, userID := logging.RequestIdentityFromLogExtras(finalCtx)
		if tenantID == "" {
			tenantID = logging.TenantIDFromContext(finalCtx)
		}
		if companyID == "" {
			companyID = logging.CompanyIDFromContext(finalCtx)
		}
		if userID == "" {
			userID = logging.UserIDFromContext(finalCtx)
		}
		if tenantID != "" {
			span.SetAttributes(attribute.String("tenant.id", tenantID))
		}
		if companyID != "" {
			span.SetAttributes(attribute.String("company.id", companyID))
		}
		if userID != "" {
			span.SetAttributes(attribute.String("user.id", userID))
		}
		observability.FinishSentryHTTPTransaction(finalCtx, sentryTransaction, r.Method, resolvedRoute, ww.Status())
		observability.EndHTTPSpan(span, ww.Status(), started)
	})
}
