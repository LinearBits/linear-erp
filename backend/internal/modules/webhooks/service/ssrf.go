package service

import (
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// SafeHTTPClient returns the platform's SSRF-safe client (each connection is
// pinned to a validated public IP) that never follows redirects: a 307/308
// would re-send the signed payload to a host outside the webhook's configured
// URL and allow-list, so a 3xx is reported as a failed delivery.
func SafeHTTPClient(timeout time.Duration) *http.Client {
	c := safehttp.NewClient(timeout)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}
