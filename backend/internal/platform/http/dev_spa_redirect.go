package http

import (
	"net/http"
	"strings"
)

const defaultFrontendDevPort = "5174"

// DevSPARedirectMiddleware redirects browser GET/HEAD requests for frontend SPA
// paths (e.g. /platform/*) to the Vite dev server. The Go API listens on :8081
// in local dev; hitting admin.localhost:8081/platform/ otherwise returns 404.
func DevSPARedirectMiddleware(enabled bool, frontendDevPort string) func(http.Handler) http.Handler {
	port := strings.TrimSpace(frontendDevPort)
	if port == "" {
		port = defaultFrontendDevPort
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !enabled {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			path := strings.ToLower(strings.TrimSpace(r.URL.Path))
			if !strings.HasPrefix(path, "/platform") {
				next.ServeHTTP(w, r)
				return
			}
			host := strings.TrimSpace(r.Host)
			if host == "" {
				next.ServeHTTP(w, r)
				return
			}
			if idx := strings.IndexByte(host, ':'); idx >= 0 {
				host = host[:idx]
			}
			scheme := requestScheme(r)
			target := scheme + "://" + host + ":" + port + r.URL.RequestURI()
			//nolint:gosec // G710: dev-only redirect to same host on configured SPA port.
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
		})
	}
}
