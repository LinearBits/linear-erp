package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// allowlistTrustedProxyCount is the hop count used to resolve client IPs for
// tenant allowlisting. ConfigureAllowlistTrustedProxyCount sets it at boot.
var allowlistTrustedProxyCount int

// ConfigureAllowlistTrustedProxyCount aligns allowlist IP resolution with
// rate-limit and audit hop-count (HTTP_TRUSTED_PROXY_COUNT).
func ConfigureAllowlistTrustedProxyCount(n int) {
	allowlistTrustedProxyCount = n
}

// TenantAllowlistSource loads a tenant's IP allowlist (erpsecurity.Store).
type TenantAllowlistSource interface {
	Get(ctx context.Context, tenantID string) (*erpsecurity.Settings, error)
}

// TenantIPAllowlistMiddleware rejects tenant requests from addresses outside
// the tenant's allowlist. API-key requests are the "api" surface, everything
// else the "web" surface; each is enforced only when the tenant turned it on.
// Platform operators (including impersonation) are not tenant traffic. Runs
// after TenantScopeMiddleware; a failed lookup fails closed.
func TenantIPAllowlistMiddleware(source TenantAllowlistSource) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.TenantID == "" || scope.ImpersonatorID != "" || tenant.IsPlatformAdminRole(scope.Role) {
				next.ServeHTTP(w, r)
				return
			}
			settings, err := source.Get(r.Context(), scope.TenantID)
			if err != nil {
				RespondError(w, r, apperr.ServiceUnavailable("tenant security settings are unavailable"))
				return
			}
			surface := "web"
			if claims := UserFromContext(r.Context()); claims != nil && strings.HasPrefix(claims.UserID, "apikey:") {
				surface = "api"
			}
			clientIP := ClientIPWithTrustedProxies(r, allowlistTrustedProxyCount)
			if !settings.AllowsClientIP(clientIP, surface) {
				logging.LogSecurityEvent(r.Context(), slog.LevelWarn, "tenant.ip_allowlist.denied", "ip_not_allowed",
					slog.String("surface", surface),
					slog.String("client_ip", clientIP),
				)
				RespondError(w, r, apperr.Forbidden("ip_not_allowed: this network is not allowed for your organization"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
