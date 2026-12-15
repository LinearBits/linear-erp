package nodes

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// ValidateOutboundURL checks a user-supplied URL before a node calls it. The
// URL must parse, use one of allowedSchemes (http and https when none are
// given) and name a host. A host that is, or resolves to, an address
// safehttp.IsBlockedIP refuses (private, loopback, link-local, metadata) is
// rejected with a message the workflow author can act on.
//
// This is an early check for a clear error, not the enforcement point: the
// safehttp dialer resolves the host itself, validates the address and connects
// to exactly that address, so a DNS answer that changes after this check is
// still refused. A host that does not resolve passes here and fails on dial.
func ValidateOutboundURL(ctx context.Context, rawURL string, allowedSchemes ...string) error {
	if len(allowedSchemes) == 0 {
		allowedSchemes = []string{"http", "https"}
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("invalid URL: %w", err)
	}
	if !slices.Contains(allowedSchemes, strings.ToLower(parsed.Scheme)) {
		return fmt.Errorf("invalid URL scheme %q: only %s is allowed", parsed.Scheme, strings.Join(allowedSchemes, ", "))
	}
	host := parsed.Hostname()
	if host == "" {
		return errors.New("invalid URL: missing host")
	}
	if safehttp.AllowPrivateIPs() {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if safehttp.IsBlockedIP(ip) {
			return blockedHostError(host)
		}
		return nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("resolve host %q: %w", host, ctxErr)
		}
		return nil
	}
	for _, addr := range addrs {
		if safehttp.IsBlockedIP(addr.IP) {
			return blockedHostError(host)
		}
	}
	return nil
}

func blockedHostError(host string) error {
	return fmt.Errorf("host %q is a private, loopback or internal address, which workflows cannot call", host)
}
