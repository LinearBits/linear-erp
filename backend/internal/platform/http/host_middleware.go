package http

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	platformcache "github.com/LinearBits/linear-erp/internal/platform/cache"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TenantResolver is the interface required by HostTenantMiddleware to look up
// tenant information by hostname.
type TenantResolver interface {
	GetTenantByHosts(ctx context.Context, hosts []string) (map[string]any, error)
}

// hostTenantCache holds resolved tenants per host. It is bounded (the key comes
// from the client's Host header) and only stores hosts that resolved to a
// tenant, so random hosts cannot grow it.
var hostTenantCache = platformcache.NewLocalTTLCache[string, map[string]any](defaultMiddlewareCacheTTL, 10_000)

// HostTenantMiddleware resolves the tenant from the request host (subdomain).
// It identifies the tenant whose Host matches the subdomain and injects its
// ID into the request context.
func HostTenantMiddleware(systemSvc TenantResolver, baseDomain string) func(http.Handler) http.Handler {
	baseDomain = strings.TrimSpace(strings.ToLower(baseDomain))

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := strings.TrimSpace(strings.ToLower(r.Host))
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}

			scope := tenant.FromContext(r.Context())

			// If host matches base domain or is IP, skip host resolution
			if host == baseDomain || net.ParseIP(host) != nil {
				next.ServeHTTP(w, r.WithContext(bootstrapSignupContext(r, scope)))
				return
			}

			subdomain := deriveTenantSubdomain(host, baseDomain)
			if baseDomain != "" && strings.HasSuffix(host, "."+baseDomain) && tenant.IsReservedHost(subdomain) {
				next.ServeHTTP(w, r.WithContext(bootstrapSignupContext(r, scope)))
				return
			}
			candidates := []string{host}
			if !tenant.IsReservedHost(subdomain) && subdomain != host {
				candidates = append(candidates, subdomain)
			}

			if len(candidates) == 0 {
				next.ServeHTTP(w, r)
				return
			}

			cacheKey := strings.Join(candidates, "\x00")
			t, ok := hostTenantCache.Get(time.Now(), cacheKey)
			if !ok {
				var err error
				t, err = systemSvc.GetTenantByHosts(r.Context(), candidates)
				if err != nil {
					// Fail closed: without the host's tenant the host-vs-token
					// checks downstream cannot run.
					logging.InfraEvent(
						r.Context(), slog.LevelError, "http.host_resolution.failed",
						slog.String("host", host),
						slog.Any("candidates", candidates),
						logging.ErrorAttr(err),
					)
					RespondError(w, r, apperr.ServiceUnavailable("tenant lookup unavailable"))
					return
				}
				if t != nil {
					hostTenantCache.Set(time.Now(), cacheKey, t)
				}
			}
			if t == nil {
				next.ServeHTTP(w, r.WithContext(bootstrapSignupContext(r, scope)))
				return
			}

			tenantID, _ := t["id"].(string)
			tenantID = tenant.SanitizeID(strings.TrimSpace(tenantID))
			if tenantID != "" {
				// Inject tenant ID into context scope. This allows public endpoints
				// (like registration) to be aware of the tenant context from the host.
				scope.TenantID = tenantID
				scope.SignupMode = tenant.SignupModeCustomer
				ctx := tenant.WithScope(r.Context(), scope)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// bootstrapSignupContext marks a request whose host names no tenant: signup
// there creates a workspace owner, unless the page names its store in
// X-Tenant-Hint (a store page calling the API on another host).
func bootstrapSignupContext(r *http.Request, scope tenant.Scope) context.Context {
	scope.SignupMode = tenant.SignupModeTenantBootstrap
	ctx := tenant.WithScope(r.Context(), scope)
	return tenant.WithSignupHint(ctx, r.Header.Get("X-Tenant-Hint"))
}

func deriveTenantSubdomain(host, baseDomain string) string {
	if host == "" {
		return ""
	}
	parts := strings.Split(host, ".")

	if baseDomain != "" && strings.HasSuffix(host, "."+baseDomain) {
		return strings.TrimSuffix(host, "."+baseDomain)
	}
	if len(parts) > 1 {
		return parts[0]
	}
	return ""
}

// IsReservedTenantHost reports whether a subdomain label is reserved for platform routing (not a tenant workspace slug).
func IsReservedTenantHost(value string) bool {
	return tenant.IsReservedHost(value)
}
