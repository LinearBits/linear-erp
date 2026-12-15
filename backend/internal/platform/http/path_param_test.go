package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestDecodedURLParamUnescapesRawPathSegments(t *testing.T) {
	cases := map[string]string{
		"/templates/variant%3Apos.checkout.strict": "variant:pos.checkout.strict",
		"/templates/Report%20%281%29.csv":          "Report (1).csv",
		"/templates/a%2Bb%20%26%20c.txt":           "a+b & c.txt",
		"/templates/plain-id":                      "plain-id",
		"/templates/100%25":                        "100%",
		// A literal "%41" in a name arrives as "%2541" and must not decode twice.
		"/templates/report%2541.csv": "report%41.csv",
	}
	for path, want := range cases {
		var raw, got string
		router := chi.NewRouter()
		router.Get("/templates/{id}", func(w http.ResponseWriter, r *http.Request) {
			raw = chi.URLParam(r, "id")
			got = DecodedURLParam(r, "id")
		})
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
		if got != want {
			t.Errorf("%s: DecodedURLParam = %q (chi gave %q), want %q", path, got, raw, want)
		}
	}
}

func TestDecodedURLParamKeepsMalformedEscapes(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/files/x", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("name", "bad%zz")
	req = req.WithContext(contextWithRoute(req, rctx))
	if got := DecodedURLParam(req, "name"); got != "bad%zz" {
		t.Fatalf("malformed escape should be returned unchanged, got %q", got)
	}
}

func contextWithRoute(r *http.Request, rctx *chi.Context) context.Context {
	return context.WithValue(r.Context(), chi.RouteCtxKey, rctx)
}
