package ratelimit

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// trustedProxyCount is the operator-configured number of rightmost
// X-Forwarded-For hops appended by our own proxies. It is read on the rate-limit
// hot path to derive the bucketing IP the same way the request logger does,
// instead of the multi-header heuristic an upstream-injected XFF can influence.
var trustedProxyCount atomic.Int32

// ConfigureTrustedProxyCount sets how many rightmost X-Forwarded-For hops to
// trust when deriving the rate-limit bucketing IP. Call once at startup with the
// same value used for request logging (HTTP_TRUSTED_PROXY_COUNT). When <= 0 the
// limiter falls back to the heuristic IP resolution.
func ConfigureTrustedProxyCount(n int) {
	if n < 0 {
		n = 0
	}
	trustedProxyCount.Store(int32(n))
}

func rateLimitKey(r *http.Request) string {
	return fmt.Sprintf("rl:ip:%s", platformhttp.ClientIPWithTrustedProxies(r, int(trustedProxyCount.Load())))
}

func deriveGlobalIPTarget(r *http.Request, policy string, limit int) rateLimitTarget {
	return rateLimitTarget{
		policy:      policy,
		metricScope: "global_ip",
		key:         rateLimitKey(r),
		limit:       limit,
	}
}

func deriveEmptyTenantTarget(r *http.Request, limit int) rateLimitTarget {
	return rateLimitTarget{
		policy:      "tenant_empty",
		metricScope: "tenant_empty",
		key:         "rl:tenant:empty:" + rateLimitKey(r),
		limit:       limit,
	}
}

func deriveTenantTarget(tenantID string, limit int) rateLimitTarget {
	return rateLimitTarget{
		policy:      "tenant",
		metricScope: "tenant",
		key:         fmt.Sprintf("rl:tenant:%s", tenantID),
		tenantID:    tenantID,
		limit:       limit,
	}
}

func deriveFunctionTarget(funcName, tenantID string, limit int, policy string) rateLimitTarget {
	return rateLimitTarget{
		policy:      policy,
		metricScope: "function",
		key:         fmt.Sprintf("rl:fn:%s:%s", funcName, tenantID),
		tenantID:    tenantID,
		function:    funcName,
		limit:       limit,
	}
}

func resolveFunctionTarget(
	r *http.Request,
	limits map[string]int,
	policy string,
) (rateLimitTarget, bool) {
	funcName := strings.TrimSpace(chi.URLParam(r, "fn"))
	if funcName == "" {
		// Mounted with Use on the /functions router, the middleware runs before
		// chi resolves {fn}: read the name off the path instead, or no limit
		// would ever apply.
		funcName = functionNameFromPath(r.URL.Path)
	}
	if funcName == "" {
		return rateLimitTarget{}, false
	}
	limit, ok := limits[funcName]
	if !ok {
		return rateLimitTarget{}, false
	}
	scope := tenant.FromContext(r.Context())
	target := deriveFunctionTarget(funcName, scope.TenantID, limit, policy)
	if scope.UserID == "" {
		// The public functions (signup, invitation, password reset) run without a
		// signed-in caller. One bucket per tenant (one for the whole platform on
		// the apex host) let a single client use up the limit for everybody, so
		// an anonymous caller is limited per client IP.
		target.key += ":" + rateLimitKey(r)
	}
	return target, true
}

// functionNameFromPath returns {fn} of a /functions/{fn} path, or "".
// Whitespace around the segment is trimmed so padded probes still charge the
// target function's bucket before dispatch rejects the non-canonical name.
func functionNameFromPath(path string) string {
	idx := strings.LastIndex(path, "/functions/")
	if idx < 0 {
		return ""
	}
	name := strings.TrimSpace(strings.Trim(path[idx+len("/functions/"):], "/"))
	if name == "" || strings.Contains(name, "/") {
		return ""
	}
	return name
}

// isAuthSensitivePath reports whether a request path is auth/login-sensitive and
// must fail toward stricter limits (never looser) when distributed limiting is
// degraded. Matched conservatively against the request path so brute-force and
// credential-stuffing protection cannot be loosened by a Redis outage.
func isAuthSensitivePath(p string) bool {
	p = strings.ToLower(p)
	return strings.Contains(p, "login") ||
		strings.Contains(p, "/auth") ||
		strings.Contains(p, "password") ||
		strings.Contains(p, "/token") ||
		strings.Contains(p, "/mfa") ||
		strings.Contains(p, "/otp")
}
