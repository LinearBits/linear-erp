package service

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// ValidateWebhookURL rejects URLs that could be used for SSRF against internal networks.
// When WEBHOOK_ALLOWED_HOSTS is set (comma-separated), the host must match an entry.
// Returns the validated IP address(es) to prevent DNS rebinding attacks.
func ValidateWebhookURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("the address is not a valid URL: %w", err)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("the address must start with https:// or http://")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("the address needs a host name, such as https://example.com/hook")
	}

	allowlist := strings.TrimSpace(os.Getenv("WEBHOOK_ALLOWED_HOSTS"))
	if env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))); (env == "production" || env == "staging") && allowlist == "" {
		return "", fmt.Errorf("WEBHOOK_ALLOWED_HOSTS is required")
	}
	if allowlist != "" {
		allowed := false
		for _, entry := range strings.Split(allowlist, ",") {
			if strings.EqualFold(strings.TrimSpace(entry), host) {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", fmt.Errorf("%s is not on the list of hosts webhooks may be sent to; ask support to add it", host)
		}
	}

	validatedIP, err := rejectPrivateHost(host)
	if err != nil {
		return "", err
	}
	return validatedIP, nil
}

// The address policy's refusals, told apart from a malformed URL so a test
// send can report "private address" rather than "bad address".
var (
	errLocalAddress   = errors.New("the address must be reachable from the internet, not this server")
	errNonUnicast     = errors.New("the address must be a public one that the internet can reach")
	errPrivateAddress = errors.New("the address is on a private network; use a public one that the internet can reach")
)

func isPrivateAddressError(err error) bool {
	return errors.Is(err, errLocalAddress) || errors.Is(err, errNonUnicast) || errors.Is(err, errPrivateAddress)
}

// hostLookupTimeout bounds the DNS lookup of a webhook host.
const hostLookupTimeout = 5 * time.Second

func rejectPrivateHost(host string) (string, error) {
	if strings.EqualFold(host, "localhost") {
		return "", errLocalAddress
	}

	ip := net.ParseIP(host)
	if ip == nil {
		// Bounded: this runs on the delivery worker too, and a name server that
		// never answers must not hold a worker.
		ctx, cancel := context.WithTimeout(context.Background(), hostLookupTimeout)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			// Fail closed at registration — do not accept hosts that cannot be resolved.
			return "", hostNotFoundError{cause: err}
		}
		for _, resolved := range addrs {
			if err := rejectPrivateIP(resolved.IP); err != nil {
				return "", err
			}
		}
		if len(addrs) == 0 {
			return "", fmt.Errorf("the host name could not be found; check the spelling")
		}
		return addrs[0].IP.String(), nil
	}
	if err := rejectPrivateIP(ip); err != nil {
		return "", err
	}
	return ip.String(), nil
}

// rejectPrivateIP applies the same address policy as the delivery dialer
// (safehttp.IsBlockedIP: loopback, RFC 1918, link-local and cloud metadata,
// CGNAT, 0.0.0.0/8, NAT64, unique-local) plus non-unicast targets, so a URL
// accepted here is one delivery can reach.
func rejectPrivateIP(ip net.IP) error {
	if !ip.IsGlobalUnicast() {
		return errNonUnicast
	}
	if safehttp.IsBlockedIP(ip) {
		return errPrivateAddress
	}
	return nil
}

// hostNotFoundError reads as a sentence for the person adding the webhook and
// still unwraps to the resolver's error, which delivery classifies by.
type hostNotFoundError struct{ cause error }

func (e hostNotFoundError) Error() string {
	return "the host name could not be found; check the spelling"
}

func (e hostNotFoundError) Unwrap() error { return e.cause }
