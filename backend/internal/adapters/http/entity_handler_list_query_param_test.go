package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// The web client sends a list's advanced query as the JSON parameter "query"
// on GET /entities/{entity}. The parser dropped it, so a list filtered by
// custom rules or facets came back unfiltered.
func TestReadEntityPageRequest_GETCarriesTheAdvancedQuery(t *testing.T) {
	query := url.Values{
		"query": {`{"custom_rules":[{"field":"status","operator":"equals","value":"open"}]}`},
		"size":  {"20"},
	}
	r := httptest.NewRequest(http.MethodGet, "/entities/Ticket?"+query.Encode(), nil)
	req, err := readEntityPageRequest(r, true)
	if err != nil {
		t.Fatal(err)
	}
	rules, _ := req.Query["custom_rules"].([]any)
	if len(rules) != 1 {
		t.Fatalf("query = %v, want the one custom rule the client sent", req.Query)
	}
	if !listUsesAdvancedPath(req) {
		t.Fatal("a list with an advanced query must take the advanced path, where the rules are applied")
	}
	if fields := advancedQueryFields(req.Query); len(fields) != 1 || fields[0] != "status" {
		t.Fatalf("rule fields = %v, want [status] (they are checked against what the role may read)", fields)
	}

	bad := httptest.NewRequest(http.MethodGet, "/entities/Ticket?query=%7Bnot-json", nil)
	if _, err := readEntityPageRequest(bad, true); !apperr.IsBadRequest(err) {
		t.Fatalf("malformed query: err = %v, want 400 instead of an unfiltered list", err)
	}

	plain := httptest.NewRequest(http.MethodGet, "/entities/Ticket?size=20", nil)
	if req, err := readEntityPageRequest(plain, true); err != nil || len(req.Query) != 0 || listUsesAdvancedPath(req) {
		t.Fatalf("list without a query: req=%+v err=%v, want the plain path", req, err)
	}
}
