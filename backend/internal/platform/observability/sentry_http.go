package observability

import (
	"context"
	"net/http"
	"strings"

	"github.com/getsentry/sentry-go"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func StartSentryHTTPTransaction(ctx context.Context, r *http.Request) (context.Context, *sentry.Span) {
	if !sentryActive.Load() || r == nil {
		return ctx, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var hub *sentry.Hub
	if existing := sentry.GetHubFromContext(ctx); existing != nil {
		hub = existing.Clone()
	} else {
		hub = sentry.CurrentHub().Clone()
	}
	ctx = sentry.SetHubOnContext(ctx, hub)
	method := metricMethod(r.Method)
	hub.ConfigureScope(func(scope *sentry.Scope) {
		scope.SetTag("http.method", method)
		if requestID := logging.RequestIDFromContext(ctx); requestID != "" {
			scope.SetTag("request_id", requestID)
		}
	})

	transaction := sentry.StartTransaction(
		ctx,
		method+" request",
		sentry.ContinueTrace(
			hub,
			r.Header.Get(sentry.SentryTraceHeader),
			r.Header.Get(sentry.SentryBaggageHeader),
		),
		sentry.WithOpName("http.server"),
		sentry.WithTransactionSource(sentry.SourceCustom),
		sentry.WithSpanOrigin(sentry.SpanOriginStdLib),
	)
	return transaction.Context(), transaction
}

func SentryTransactionFromContext(ctx context.Context) *sentry.Span {
	if ctx == nil {
		return nil
	}
	return sentry.TransactionFromContext(ctx)
}

func UpdateSentryHTTPTransaction(ctx context.Context, transaction *sentry.Span, method, route string) {
	if transaction == nil {
		return
	}
	route = stableSentryRoute(route)
	// The method is whatever the client sent: name the transaction by a known
	// method or "other", as the metrics do, not by one name per invented verb.
	method = metricMethod(strings.TrimSpace(method))
	transaction.Name = method + " " + route
	transaction.Source = sentry.SourceRoute
	transaction.SetData("http.request.method", method)
	transaction.SetData("http.route", route)

	if hub := sentry.GetHubFromContext(ctx); hub != nil {
		hub.ConfigureScope(func(scope *sentry.Scope) {
			scope.SetTag("http.method", method)
			scope.SetTag("http.route", route)
			tenantID, companyID, userID := logging.RequestIdentityFromLogExtras(ctx)
			if tenantID == "" {
				tenantID = logging.TenantIDFromContext(ctx)
			}
			if companyID == "" {
				companyID = logging.CompanyIDFromContext(ctx)
			}
			if userID == "" {
				userID = logging.UserIDFromContext(ctx)
			}
			if tenantID != "" {
				scope.SetTag("tenant_id", tenantID)
			}
			if companyID != "" {
				scope.SetTag("company_id", companyID)
			}
			if userID != "" {
				scope.SetUser(sentry.User{ID: userID})
			}
		})
	}
}

func FinishSentryHTTPTransaction(ctx context.Context, transaction *sentry.Span, method, route string, status int) {
	if transaction == nil {
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	UpdateSentryHTTPTransaction(ctx, transaction, method, route)
	transaction.Status = sentry.HTTPtoSpanStatus(status)
	transaction.SetData("http.response.status_code", status)
	transaction.Finish()
}

func stableSentryRoute(route string) string {
	route = strings.TrimSpace(route)
	if route == "" || !strings.HasPrefix(route, "/") {
		return "unmatched"
	}
	return route
}
