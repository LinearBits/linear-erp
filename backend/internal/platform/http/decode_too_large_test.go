package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A body over the limit is 413 whether the middleware sees it by
// Content-Length or the decoder meets the limit while reading (a chunked
// request); the decoder used to answer 400.
func TestDecodeJSON_OversizedBodyIsPayloadTooLarge(t *testing.T) {
	bodies := map[string]string{
		"oversized value":    `{"name":"` + strings.Repeat("a", MaxRequestBodyBytes) + `"}`,
		"oversized trailing": `{"name":"a"}` + strings.Repeat(" ", MaxRequestBodyBytes),
	}
	for name, body := range bodies {
		for _, decode := range []func(*http.Request, any) error{DecodeJSON, DecodeJSONStrict, DecodeOptionalJSON} {
			var dst struct {
				Name string `json:"name"`
			}
			err := decode(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &dst)
			if got := apperr.HTTPStatus(err); got != http.StatusRequestEntityTooLarge {
				t.Fatalf("%s: status %d (%v), want 413", name, got, err)
			}
		}
	}
}
