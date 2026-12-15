package http

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type resolvedClientIPKey struct{}

// WithResolvedClientIP attaches an upstream host-verified client IP (such as
// Pad's shared/clientip.From when embedded) so ERP rate limiting, tenant IP
// allowlists, audit logs, and request logs share the host's edge-trust model.
func WithResolvedClientIP(ctx context.Context, ip string) context.Context {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ctx
	}
	return context.WithValue(ctx, resolvedClientIPKey{}, ip)
}

// ResolvedClientIPFromContext returns the host-verified client IP if attached.
func ResolvedClientIPFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	v, ok := ctx.Value(resolvedClientIPKey{}).(string)
	return v, ok && v != ""
}

// ClientIP returns the verified client IP from the request.
// X-Forwarded-For and X-Real-IP are only considered when RemoteAddr is a
// private/loopback address. Unlike earlier multi-pass heuristics, it takes only
// the rightmost valid hop in X-Forwarded-For (never walking left past private
// or malformed entries into client-supplied hops) and never reads spoofable
// vendor headers (CF-Connecting-IP, True-Client-IP, X-Client-IP).
func ClientIP(r *http.Request) string {
	if r != nil {
		if resolved, ok := ResolvedClientIPFromContext(r.Context()); ok {
			return resolved
		}
	}
	ip := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(ip); err == nil && host != "" {
		ip = host
	}
	if !IsTrustedProxyAddr(ip) {
		return ip
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		hops := strings.Split(forwarded, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			hop := strings.TrimSpace(hops[i])
			if hop == "" {
				continue
			}
			if _, err := netip.ParseAddr(hop); err == nil {
				return hop
			}
			// Rightmost non-empty entry is invalid — do not walk left into
			// potentially caller-controlled entries.
			return ip
		}
	}
	if xRealIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); xRealIP != "" {
		if _, err := netip.ParseAddr(xRealIP); err == nil {
			return xRealIP
		}
	}
	return ip
}

// ClientIPWithTrustedProxies resolves the client IP using the same
// hop-count-aware logic as the request logger (clientIPFromRequest): it skips
// the trustedProxyCount rightmost X-Forwarded-For entries our own proxies
// appended, takes the entry before them, and ignores alternate client-IP
// headers (X-Real-IP, CF-*, True-Client-IP). Rate limits, IP allowlists, audit
// and logs so name the same address, and a caller-sent XFF cannot steer it.
//
// When trustedProxyCount <= 0 (no trusted proxies configured), it uses only
// RemoteAddr (via clientIPFromRequest) so forwarded headers cannot be spoofed.
func ClientIPWithTrustedProxies(r *http.Request, trustedProxyCount int) string {
	ip, _ := clientIPFromRequest(r, trustedProxyCount)
	return ip
}

// IsTrustedProxyAddr returns true if the remote address is private/loopback.
func IsTrustedProxyAddr(remoteAddr string) bool {
	parsed, err := netip.ParseAddr(strings.TrimSpace(remoteAddr))
	if err != nil {
		return false
	}
	return parsed.IsLoopback() || parsed.IsPrivate()
}
