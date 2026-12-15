package http

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// IsAdminLoginSurface reports whether the request arrived on the dedicated platform
// admin surface (reserved "admin" subdomain, e.g. admin.localhost / admin.example.com).
func IsAdminLoginSurface(r *http.Request) bool {
	host := pageHost(r)
	if host == "" {
		return false
	}
	if idx := strings.IndexByte(host, ':'); idx >= 0 {
		host = host[:idx]
	}
	label := host
	if idx := strings.IndexByte(host, '.'); idx > 0 {
		label = host[:idx]
	}
	return label == "admin"
}

// pageHost returns the host of the page that sent the request. In production
// the app is served from another host than the API (admin.example.com calls
// api.example.com), so the request host never names the surface: the browser's
// Origin does, and the origin check has already admitted it. A request without
// an Origin is judged by the host it arrived on.
func pageHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	if origin, err := url.Parse(strings.TrimSpace(r.Header.Get("Origin"))); err == nil && origin.Host != "" {
		return strings.ToLower(origin.Host)
	}
	return effectiveRequestHost(r)
}

// PlatformAdminLoginRedirectURL builds the admin-subdomain login URL for the request host.
func PlatformAdminLoginRedirectURL(r *http.Request) string {
	if r == nil {
		return "/platform/Login"
	}
	host := strings.TrimSpace(strings.ToLower(effectiveRequestHost(r)))
	if host == "" {
		return "/platform/Login"
	}
	port := ""
	if idx := strings.IndexByte(host, ':'); idx >= 0 {
		port = host[idx:]
		host = host[:idx]
	}
	parts := strings.Split(host, ".")
	baseDomain := host
	if len(parts) > 2 {
		baseDomain = strings.Join(parts[1:], ".")
	} else if len(parts) == 2 && parts[1] == "localhost" {
		baseDomain = "localhost"
	}
	targetHost := "admin." + baseDomain
	if baseDomain == "localhost" || host == "127.0.0.1" {
		targetHost = "admin.localhost"
	}
	scheme := requestScheme(r)
	return fmt.Sprintf("%s://%s%s/platform/Login", scheme, targetHost, port)
}

// RequestScheme reports the effective scheme ("https" or "http") for r,
// trusting X-Forwarded-Proto only from configured proxy addresses.
func RequestScheme(r *http.Request) string {
	return requestScheme(r)
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if IsTrustedProxyAddr(host) {
		if xf := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xf != "" {
			proto := strings.ToLower(strings.TrimSpace(strings.Split(xf, ",")[0]))
			if proto == "https" || proto == "http" {
				return proto
			}
		}
	}
	return "http"
}

// effectiveRequestHost returns the browser-facing host for surface checks.
//
// In local dev the Vite proxy forwards API calls to loopback with changeOrigin,
// so r.Host is 127.0.0.1:8081 while the user is on admin.localhost:5174.
// X-Forwarded-Host is honored only when the direct Host is loopback so external
// clients cannot spoof the admin surface by setting that header themselves.
func effectiveRequestHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	direct := strings.TrimSpace(strings.ToLower(r.Host))
	if direct == "" {
		return forwardedRequestHost(r)
	}
	if !isLoopbackHost(direct) {
		return direct
	}
	if forwarded := forwardedRequestHost(r); forwarded != "" {
		return forwarded
	}
	return direct
}

func forwardedRequestHost(r *http.Request) string {
	xf := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if xf == "" {
		return ""
	}
	if idx := strings.IndexByte(xf, ','); idx >= 0 {
		xf = strings.TrimSpace(xf[:idx])
	}
	return strings.ToLower(xf)
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "" {
		return false
	}
	if idx := strings.IndexByte(h, ':'); idx >= 0 {
		h = h[:idx]
	}
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}
