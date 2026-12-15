package httpbreaker

import (
	"errors"
	"net/http"
	"strings"
)

// defaultMaxRedirects is the chain Go's own client follows when it has no
// redirect policy.
const defaultMaxRedirects = 10

// keepCredentialsHome returns a client that follows the redirects of a request
// carrying a credential only on the host it was sent to, and never from https
// to http. Go forwards every header but Authorization and Cookie to wherever a
// redirect points, so an API key in its own header would reach the redirect's
// host. A redirect that is not followed is returned as the response.
func keepCredentialsHome(client *http.Client) *http.Client {
	guarded := *client
	next := client.CheckRedirect
	guarded.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		from := via[0].URL
		if !strings.EqualFold(req.URL.Host, from.Host) || (from.Scheme == "https" && req.URL.Scheme != "https") {
			return http.ErrUseLastResponse
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= defaultMaxRedirects {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &guarded
}
