package http

import (
	"errors"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// RecoveryMiddleware replaces chi's default Recoverer with a structured JSON
// recovery that reports the panic and returns a machine-readable error response.
// RequestLoggerMiddleware owns the single structured request-failure log.
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rv := recover(); rv != nil {
				if rvErr, ok := rv.(error); ok && errors.Is(rvErr, http.ErrAbortHandler) {
					// Deliberate abort of a response already in flight.
					panic(rv)
				}
				sentryRoute := matchedRoutePattern(r)
				observability.UpdateSentryHTTPTransaction(r.Context(), observability.SentryTransactionFromContext(r.Context()), r.Method, sentryRoute)
				observability.ReportPanic(r.Context(), rv, map[string]string{
					"event":  "http.request.panic_recovered",
					"method": r.Method,
					"route":  sentryRoute,
				})

				respondErrorWithoutReporting(
					w,
					r,
					apperr.Internal("an internal error occurred", nil).WithErrorCode(apperr.ErrCodePanic),
				)
			}
		}()

		next.ServeHTTP(w, r)
	})
}
