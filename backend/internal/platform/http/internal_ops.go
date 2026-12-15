package http

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// InternalOpsMiddleware protects scrape and operator endpoints (/metrics,
// /workerz, /startupz, /version). Loopback is always allowed. A bearer token
// (METRICS_BEARER_TOKEN) allows remote scrapes. Everyone else gets 404 so the
// surface is not advertised.
func InternalOpsMiddleware(token string) func(http.Handler) http.Handler {
	want := strings.TrimSpace(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isLoopbackRemoteAddr(r.RemoteAddr) && !hasForwardedProxyHeader(r) {
				next.ServeHTTP(w, r)
				return
			}
			if want != "" && bearerMatches(r.Header.Get("Authorization"), want) {
				next.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
		})
	}
}

func hasForwardedProxyHeader(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, h := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "CF-Connecting-IP"} {
		if strings.TrimSpace(r.Header.Get(h)) != "" {
			return true
		}
	}
	return false
}

func bearerMatches(header, want string) bool {
	got := strings.TrimSpace(header)
	const prefix = "Bearer "
	if !strings.HasPrefix(got, prefix) {
		return false
	}
	got = strings.TrimSpace(strings.TrimPrefix(got, prefix))
	if got == "" || want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func isLoopbackRemoteAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	if host == "" {
		return false
	}
	parsed, err := netip.ParseAddr(host)
	if err != nil {
		return isLoopbackHost(host)
	}
	return parsed.IsLoopback()
}
