package http

import (
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
)

// DecodedURLParam returns a chi path parameter with percent-encoding removed.
//
// chi matches against r.URL.RawPath whenever the request path carries
// escapes Go would not produce itself (for example "%3A" or "%20"), so
// chi.URLParam then hands back the still-encoded segment. Identifiers that
// can contain such characters — template ids like "variant:pos.checkout" or
// uploaded file names — must be read through this helper. When RawPath is
// empty chi matched the already-decoded path, so the value is returned as is
// (a literal "%41" in a file name must not be decoded twice). A segment that
// is not valid percent-encoding is returned unchanged.
func DecodedURLParam(r *http.Request, key string) string {
	raw := chi.URLParam(r, key)
	if r.URL.RawPath == "" {
		return raw
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}

// IsValidFunctionName reports whether name is a canonical ERP RPC function
// identifier (non-empty ASCII letters, digits, underscores, or hyphens, with no
// leading/trailing whitespace or path separators). Rejecting non-canonical
// names stops whitespace-padded URLs (e.g. "/functions/platformDeleteTenant%20")
// from drifting between path-based auth/rate-limit middleware and dispatch.
func IsValidFunctionName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}
