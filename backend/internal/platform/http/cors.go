package http

import (
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// SplitCORSOrigins separates exact origins from wildcard patterns like
// "https://*.linearbits.com". For wildcards it returns the suffix
// (e.g. ".linearbits.com") prefixed by the scheme.
func SplitCORSOrigins(origins []string) (exact []string, wildcardSuffixes []string) {
	for _, o := range origins {
		if idx := strings.Index(o, "://*."); idx > 0 {
			suffix := o[idx+4:]
			scheme := o[:idx+3]
			wildcardSuffixes = append(wildcardSuffixes, scheme+suffix)
		} else {
			exact = append(exact, o)
		}
	}
	return
}

// MatchWildcardOrigin checks whether origin matches a wildcard pattern.
// schemeSuffix is of the form "https://.linearbits.com" (scheme + domain suffix).
func MatchWildcardOrigin(origin, schemeSuffix string) bool {
	if strings.Contains(origin, "\\") || strings.Contains(origin, "#") {
		return false
	}
	schemeEnd := strings.Index(schemeSuffix, "://")
	if schemeEnd <= 0 {
		return false
	}
	scheme := strings.ToLower(schemeSuffix[:schemeEnd])
	domainSuffix := strings.ToLower(schemeSuffix[schemeEnd+3:])
	if !strings.HasPrefix(domainSuffix, ".") || len(domainSuffix) <= 1 {
		return false
	}

	u, err := url.Parse(origin)
	if err != nil || u.Opaque != "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	if !strings.EqualFold(u.Scheme, scheme) {
		return false
	}
	host := strings.ToLower(u.Host)
	if host == "" || strings.Contains(host, ":") {
		return false
	}
	if !strings.HasSuffix(host, domainSuffix) || len(host) <= len(domainSuffix) {
		return false
	}
	return isStrictDNSLabels(host[:len(host)-len(domainSuffix)])
}

func isStrictDNSLabels(s string) bool {
	if s == "" {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
			if i == 0 || i == len(label)-1 {
				if !isAlnum {
					return false
				}
			} else if !isAlnum && c != '-' {
				return false
			}
		}
	}
	return true
}

// isLoopbackOrigin reports an http(s) origin on this machine: localhost,
// 127.0.0.1, ::1 or a *.localhost tenant subdomain, on any port.
func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return strings.HasSuffix(host, ".localhost")
}

// NewOriginMatcher returns the one browser-origin rule of the server. CORS,
// the Origin check on writes, WebSocket upgrades, OIDC redirects and email
// links all decide with it. An origin is allowed when it equals an entry of
// allowedOrigins, matches a tenant wildcard like https://*.example.com, or, in
// development only, is a loopback origin on any port: Vite, previews and
// private stacks run on many ports and *.localhost tenant subdomains, and no
// remote site can serve a loopback origin.
func NewOriginMatcher(allowedOrigins []string) func(origin string) bool {
	normalized := make([]string, 0, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/")); o != "" {
			normalized = append(normalized, o)
		}
	}
	exactOrigins, wildcardSuffixes := SplitCORSOrigins(normalized)
	exact := make(map[string]struct{}, len(exactOrigins))
	for _, o := range exactOrigins {
		exact[o] = struct{}{}
	}
	allowLoopback := config.ProcessEnv().IsDevelopment()
	return func(origin string) bool {
		origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if origin == "" || origin == "null" {
			return false
		}
		if _, ok := exact[origin]; ok {
			return true
		}
		for _, schemeSuffix := range wildcardSuffixes {
			if MatchWildcardOrigin(origin, schemeSuffix) {
				return true
			}
		}
		return allowLoopback && isLoopbackOrigin(origin)
	}
}

// IsAllowedCORSOrigin reports whether origin passes NewOriginMatcher(allowedOrigins).
func IsAllowedCORSOrigin(origin string, allowedOrigins []string) bool {
	return NewOriginMatcher(allowedOrigins)(origin)
}

// IsDangerousCORSWildcard reports origins that match any host (*), not tenant-scoped
// patterns like https://*.example.com.
func IsDangerousCORSWildcard(origin string) bool {
	return config.IsDangerousCORSWildcard(origin)
}

// ValidateCORSOriginsForProduction rejects bare or non-tenant-scoped wildcard
// origins outside development. Defense in depth alongside config validation at boot.
func ValidateCORSOriginsForProduction(origins []string, isDevelopment bool) error {
	if isDevelopment {
		return nil
	}
	for _, origin := range origins {
		if IsDangerousCORSWildcard(origin) {
			err := fmt.Errorf("dangerous CORS wildcard %q not allowed in production", origin)
			ctx := logging.RootContext("http", "cors")
			logging.InfraEvent(
				ctx, slog.LevelWarn, "http.cors.dangerous_wildcard",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "http.ValidateCORSOriginsForProduction"),
				slog.String(logging.FieldFailureStep, "validate"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
			return err
		}
	}
	return nil
}
