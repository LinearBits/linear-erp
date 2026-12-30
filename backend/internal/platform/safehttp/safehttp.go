// Package safehttp provides an *http.Client hardened against SSRF and
// DNS-rebinding for outbound requests to user/workflow-controlled URLs.
//
// The classic vulnerability is "check-then-connect": code validates a URL by
// resolving its hostname, sees a public IP, and then hands the *hostname* to a
// default http.Client. The client re-resolves DNS at connect time, and an
// attacker controlling the DNS record can return a private IP on that second
// lookup (DNS rebinding), reaching 127.0.0.1, RFC1918 hosts, or the cloud
// instance-metadata endpoint.
//
// This package closes that race by resolving the host inside the dialer,
// validating every candidate IP against a deny-list of private / loopback /
// link-local / metadata ranges, and dialing the *validated IP literal*
// directly so no second DNS lookup occurs. A net.Dialer.Control hook
// re-validates the kernel-level address as a belt-and-braces guard, and the
// client's redirect policy re-runs the dialer for every hop, so a redirect to
// an internal host is blocked just like the initial request.
//
// The IP-range check is IsBlockedIP. Webhook delivery calls the same function
// so a private or metadata address is rejected in both places.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"
	"github.com/LinearBits/linear-bits/shared/netguard"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// ErrBlockedAddress is returned when an outbound request targets — or is
// redirected to — an IP in a disallowed (private/internal) range.
var ErrBlockedAddress = errors.New("safehttp: request to internal/private IP address is forbidden")

// DefaultTimeout bounds the whole request (connect + headers + body) for the
// package-level Default client.
const DefaultTimeout = 30 * time.Second

// maxRedirects caps the redirect chain. Each hop is re-dialed through the
// validating dialer, so this just prevents redirect loops / amplification.
const maxRedirects = 10

// isTestBinary reports whether the current process is a Go test binary. Go test
// binaries are compiled with a ".test" suffix on os.Args[0].
func isTestBinary() bool {
	if len(os.Args) == 0 {
		return false
	}
	return strings.HasSuffix(os.Args[0], ".test")
}

// AllowPrivateIPs reports whether private-address checks may be skipped.
// ALLOW_PRIVATE_IPS=true is honored only inside a Go test binary. Any other
// process panics, matching the dialer, so a production config cannot turn
// SSRF checks off.
func AllowPrivateIPs() bool {
	if os.Getenv("ALLOW_PRIVATE_IPS") != "true" {
		return false
	}
	if !isTestBinary() {
		logging.InfraEvent(
			logging.RootContext("platform", "safehttp"),
			slog.LevelError,
			"safehttp.private_ips_disabled_forbidden",
			slog.String("module", "safehttp"),
			slog.String("operation", "allow_private_ips"),
			slog.String("failure_location", "safehttp.allowPrivateIPs"),
			slog.Bool("private_ips_enabled", true),
			slog.Bool("is_test_binary", false),
		)
		panic("safehttp: ALLOW_PRIVATE_IPS=true is not permitted outside of Go test binaries")
	}
	logging.InfraEvent(
		logging.RootContext("platform", "safehttp"),
		slog.LevelWarn,
		"safehttp.private_ips_disabled",
		slog.String("module", "safehttp"),
		slog.String("operation", "allow_private_ips"),
		slog.String("failure_location", "safehttp.allowPrivateIPs"),
		slog.Bool("private_ips_enabled", true),
		slog.Bool("is_test_binary", true),
		slog.String("message_note", "SSRF protection is disabled in this test binary"),
	)
	return true
}

// IsBlockedIP reports whether ip falls in a private, loopback, link-local, or
// metadata range. It delegates to shared/netguard so ERP and Pad enforce one
// identical SSRF blocklist.
func IsBlockedIP(ip net.IP) bool {
	return netguard.IsBlockedIP(ip)
}

// safeDialer builds a DialContext that resolves the host itself, validates each
// candidate IP, and pins the connection to a validated IP literal.
func safeDialer(timeout time.Duration) func(ctx context.Context, network, address string) (net.Conn, error) {
	resolver := net.Resolver{}

	base := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
		// Belt-and-braces: even for an already-pinned IP literal, reject if the
		// kernel-level address turns out to be in a blocked range.
		Control: func(network, address string, c syscall.RawConn) error {
			if AllowPrivateIPs() {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return fmt.Errorf("safehttp: invalid IP: %s", host)
			}
			if IsBlockedIP(ip) {
				return ErrBlockedAddress
			}
			return nil
		},
	}

	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}

		if AllowPrivateIPs() {
			return base.DialContext(ctx, network, address)
		}

		// If the host is already an IP literal, validate and dial it directly.
		if ip := net.ParseIP(host); ip != nil {
			if IsBlockedIP(ip) {
				return nil, ErrBlockedAddress
			}
			return base.DialContext(ctx, network, address)
		}

		// Resolve the hostname ourselves so the IP we validate is the IP we dial.
		ips, err := resolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, addr := range ips {
			if IsBlockedIP(addr.IP) {
				lastErr = ErrBlockedAddress
				continue
			}
			// Pin to the validated IP literal — no second DNS lookup happens.
			conn, derr := base.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), port))
			if derr != nil {
				lastErr = derr
				continue
			}
			return conn, nil
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("safehttp: no usable address for host %s", host)
		}
		return nil, lastErr
	}
}

// Dialer opens connections to addresses a user chose, such as a company's mail
// server, with the checks of NewClient: never to a private address.
func Dialer(timeout time.Duration) func(ctx context.Context, network, address string) (net.Conn, error) {
	return safeDialer(timeout)
}

// NewClient returns an *http.Client hardened against SSRF / DNS-rebinding,
// bounded by timeout. Each redirect hop is re-dialed through the validating
// dialer, and the chain is capped at maxRedirects. A timeout <= 0 uses
// DefaultTimeout.
func NewClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	transport := &http.Transport{
		DialContext:           safeDialer(timeout),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	client := egress.NewClient(egress.Options{
		Name:      "safehttp",
		Timeout:   timeout,
		Transport: transport,
	})
	// Every redirect target is re-dialed through safeDialer (which validates
	// the resolved IP), so a redirect to an internal host is refused at
	// connect time. This policy only caps the chain length.
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("safehttp: stopped after %d redirects", maxRedirects)
		}
		return nil
	}
	return client
}

// Default is a shared, ready-to-use safe client with DefaultTimeout. Callers
// that need a custom timeout should use NewClient.
var Default = NewClient(DefaultTimeout)
