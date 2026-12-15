package entityplugin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

func TestStatusHandler(t *testing.T) {
	h := entityplugin.NewStatusHandler("tips", "Tip Management")
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if body == "" || body[0] != '{' {
		t.Fatalf("expected JSON body, got %q", body)
	}
}

func TestResourceName(t *testing.T) {
	cases := map[string]string{
		"TipPool":     "tip_pool",
		"TipEntry":    "tip_entry",
		"B2bContract": "b2b_contract",
		"ApiSchema":   "api_schema",
		"APIKey":      "api_key",      // acronym boundary
		"HTTPSConfig": "https_config", // acronym boundary
		"IPAddress":   "ip_address",
		"Product":     "product",
	}
	for in, want := range cases {
		if got := entityplugin.ResourceName(in); got != want {
			t.Errorf("ResourceName(%q) = %q, want %q", in, got, want)
		}
	}
}
