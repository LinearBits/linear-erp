package http

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

const maxLoggedHeaderLen = 128

// clientIPFromRequest returns the client IP and the number of entries in
// X-Forwarded-For. trustedProxyCount is how many proxy addresses our own
// infrastructure appends after the client's.
//
// Production (infra/docker/config/nginx/default.conf.template, the Railway
// "proxy" service) is: browser -> Railway edge -> nginx -> this server. The
// edge appends the browser's address, nginx appends the address it saw
// ($proxy_add_x_forwarded_for), and this server sees nginx as RemoteAddr. The
// header is therefore "[anything the browser sent,] client, edge" (or
// "..., client, client" when nginx's real_ip trusts the edge): with the
// default count of 1 the client is always the second entry from the right.
//
// The header is read from the right because only its right end is written by
// us: a caller that sends its own X-Forwarded-For, or sits behind an office
// proxy that adds one, only lengthens the left end and cannot steer the result.
// A chain shorter than count+1, or an entry that is not an address, falls back
// to RemoteAddr. When trustedProxyCount <= 0 only RemoteAddr is used.
func clientIPFromRequest(r *http.Request, trustedProxyCount int) (ip string, forwardedChainLen int) {
	if r != nil {
		if resolved, ok := ResolvedClientIPFromContext(r.Context()); ok {
			return resolved, len(splitXFFParts(strings.Join(r.Header.Values("X-Forwarded-For"), ",")))
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	xff := strings.TrimSpace(strings.Join(r.Header.Values("X-Forwarded-For"), ","))
	if xff == "" || trustedProxyCount <= 0 || !IsTrustedProxyAddr(host) {
		return host, 0
	}
	parts := splitXFFParts(xff)
	forwardedChainLen = len(parts)
	if len(parts) <= trustedProxyCount {
		return host, forwardedChainLen
	}
	client := parts[len(parts)-1-trustedProxyCount]
	if _, err := netip.ParseAddr(client); err != nil {
		return host, forwardedChainLen
	}
	return client, forwardedChainLen
}

func splitXFFParts(xff string) []string {
	raw := strings.Split(xff, ",")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func truncateHeaderForLog(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if len(v) <= maxLoggedHeaderLen {
		return v
	}
	return v[:maxLoggedHeaderLen] + "...[truncated]"
}

// userAgentAttrs returns optional log attrs for user-agent fingerprinting (prefix + hash).
func userAgentAttrs(ua string) []slog.Attr {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return nil
	}
	prefix := ua
	if len(prefix) > 80 {
		prefix = prefix[:80]
	}
	sum := sha256.Sum256([]byte(ua))
	hash := hex.EncodeToString(sum[:8])
	return []slog.Attr{
		slog.String("user_agent_prefix", prefix),
		slog.String("user_agent_hash", hash),
	}
}
