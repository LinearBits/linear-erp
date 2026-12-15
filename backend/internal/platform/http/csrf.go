package http

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// OriginCheckMiddleware is the server's CSRF defence. State-changing requests
// (POST, PUT, PATCH, DELETE) must send an Origin (or Referer) that passes
// NewOriginMatcher, otherwise 403 "Missing origin for state-changing request"
// or "Request origin is not allowed". GET, HEAD and OPTIONS are exempt.
//
// The only ambient credentials are the refresh and POS-device cookies, which
// are SameSite and read only by the public refresh/logout/device endpoints; a
// cross-site page cannot send them, and a sibling origin that could is refused
// here. There is no double-submit token: the web app runs on app. and tenant
// subdomains while the API is on api., so it could never read one.
//
// Requests with Authorization: Bearer or an X-API-Key and no Origin pass: a
// browser attaches neither by itself, and non-browser callers (curl, scripts,
// integrations) usually send no Origin. With an Origin they are checked too.
//
// exempt names requests the check must skip: server-to-server webhooks that
// authenticate by a request signature (HMAC, Ed25519, provider secret token)
// and never by cookies. Their senders send no Origin, and with no ambient
// credential to ride there is nothing for a cross-site request to forge.
func OriginCheckMiddleware(allowedOrigins []string, exempt ...func(*http.Request) bool) func(http.Handler) http.Handler {
	matchOrigin := NewOriginMatcher(allowedOrigins)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			for _, skip := range exempt {
				if skip != nil && skip(r) {
					next.ServeHTTP(w, r)
					return
				}
			}

			authz := strings.TrimSpace(r.Header.Get("Authorization"))
			isBearerRequest := false
			if scheme, _, ok := strings.Cut(authz, " "); ok && strings.EqualFold(scheme, "Bearer") {
				isBearerRequest = true
			}

			origin := r.Header.Get("Origin")
			if origin == "" {
				origin = extractOrigin(r.Header.Get("Referer"))
			}

			// Bearer or X-API-Key requests with no Origin header are true non-browser
			// clients (curl, scripts, integrations) — allow them through without origin
			// validation: a browser attaches neither header by itself.
			// If Origin is present, validate it even for these requests to prevent
			// cross-origin requests that happen to include a Bearer token (SEC-009).
			if origin == "" && (isBearerRequest || extractAPIKey(r) != "") {
				next.ServeHTTP(w, r)
				return
			}

			// The native app signs in and refreshes before it holds a Bearer token.
			// It carries no cookie, so there is nothing for a forged request to ride.
			if IsNativeClientRequest(r) {
				next.ServeHTTP(w, r)
				return
			}

			if origin == "" {
				ctx := logging.WithOperation(r.Context(), "http", "csrf")
				logging.InfraEvent(
					ctx, slog.LevelWarn, "http.csrf.origin_missing",
					slog.String("origin", origin),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("reason", "missing_origin_and_referer"),
				)
				RespondError(w, r, apperr.Forbidden("Missing origin for state-changing request"))
				return
			}

			if matchOrigin(origin) || SameHostOrigin(origin, r) {
				next.ServeHTTP(w, r)
				return
			}

			ctx := logging.WithOperation(r.Context(), "http", "csrf")
			logging.InfraEvent(
				ctx, slog.LevelWarn, "http.csrf.origin_not_allowed",
				slog.String("origin", origin),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)
			RespondError(w, r, apperr.Forbidden("Request origin is not allowed"))
		})
	}
}

// SameHostOrigin reports whether origin matches both the request host and its
// effective scheme (http vs https).
func SameHostOrigin(origin string, r *http.Request) bool {
	if r == nil || r.Host == "" {
		return false
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if !strings.EqualFold(u.Host, r.Host) {
		return false
	}
	return strings.EqualFold(u.Scheme, sameHostExpectedScheme(r))
}

func sameHostExpectedScheme(r *http.Request) string {
	if requestScheme(r) == "https" {
		return "https"
	}
	if r.URL != nil && strings.EqualFold(r.URL.Scheme, "https") {
		return "https"
	}
	return "http"
}

func extractOrigin(referer string) string {
	if referer == "" {
		return ""
	}
	idx := strings.Index(referer, "://")
	if idx == -1 {
		return ""
	}
	rest := referer[idx+3:]
	slashIdx := strings.Index(rest, "/")
	if slashIdx == -1 {
		return referer
	}
	return referer[:idx+3+slashIdx]
}
