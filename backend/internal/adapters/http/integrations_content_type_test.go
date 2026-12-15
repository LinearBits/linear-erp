package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

// The integration endpoints decode a JSON object without a size cap of their
// own. A body labelled multipart/form-data is allowed 100 MB by the body-size
// middleware, so anything but JSON is refused before it is read.
func TestIntegrationsHandler_RefusesNonJSONBodies(t *testing.T) {
	emailSvc := &stubIntegrationEmailService{available: true}
	routes := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz).WithEmailService(emailSvc).Routes()
	post := func(contentType string) int {
		req := httptest.NewRequest(http.MethodPost, "/SendEmail", strings.NewReader(`{"to":"a@b.com","subject":"s","body":"b"}`))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, withIntegrationTestAuthRequest(req, "tenant_admin"))
		return rr.Code
	}

	for _, ct := range []string{"multipart/form-data; boundary=x", "text/plain", ""} {
		if code := post(ct); code != http.StatusUnsupportedMediaType {
			t.Fatalf("Content-Type %q: status %d, want 415", ct, code)
		}
	}
	if emailSvc.to != "" {
		t.Fatal("a refused request reached the handler")
	}
	if code := post("application/json; charset=utf-8"); code != http.StatusOK {
		t.Fatalf("JSON request: status %d", code)
	}
}
