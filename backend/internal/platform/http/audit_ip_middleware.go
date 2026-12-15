package http

import (
	"net/http"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

// AuditIPMiddleware sets the client IP on the request context so the audit
// writer can attach it to log entries. It resolves the IP using the
// operator-configured trusted-proxy X-Forwarded-For hop count (same trust
// model as the request logger and rate limiter) rather than trusting
// r.RemoteAddr verbatim, which an unvalidated proxy chain can spoof.
func AuditIPMiddleware(trustedProxyCount int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := ClientIPWithTrustedProxies(r, trustedProxyCount)
			ctx := audit.WithIPAddress(r.Context(), ip)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
