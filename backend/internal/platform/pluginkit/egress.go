package pluginkit

import (
	"context"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// EgressPort is the injectable outbound-HTTP seam. Vendor adapters (Slack,
// Stripe, AI, FX, webhooks) should resolve their HTTP client through this port
// instead of constructing their own *http.Client, so outbound traffic shares
// one SSRF-hardened transport, timeout, and (future) per-tenant policy, and can
// be mocked at one place in tests.
type EgressPort interface {
	// Do sends req with ctx applied and returns the response. Implementations
	// must apply ctx (deadline/cancellation) to the request.
	Do(ctx context.Context, req *http.Request) (*http.Response, error)
}

// SafeEgress is the production EgressPort: it routes every request through the
// SSRF/DNS-rebinding-hardened safehttp client. This is strictly safer than the
// raw &http.Client{} that vendor integrations construct today.
type SafeEgress struct{ client *http.Client }

// NewSafeEgress builds a SafeEgress bounded by timeout (<=0 uses safehttp's
// default). Backed by safehttp.NewClient so redirects are re-validated.
func NewSafeEgress(timeout time.Duration) SafeEgress {
	return SafeEgress{client: safehttp.NewClient(timeout)}
}

// Do applies ctx to req and sends it through the hardened client.
func (e SafeEgress) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	//nolint:gosec // G704: e.client enforces SSRF/DNS-rebinding checks via safehttp.NewClient.
	return e.client.Do(req.WithContext(ctx))
}
