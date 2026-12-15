package httpbreaker

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Go forwards a custom header such as X-API-Key to wherever a redirect points:
// a destination that redirected a credentialed call received its key.
func TestSendKeepsACredentialOnTheHostItWasSentTo(t *testing.T) {
	var leaked atomic.Value
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Store(r.Header.Get("X-API-Key"))
	}))
	t.Cleanup(elsewhere.Close)
	var sameHost atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, elsewhere.URL+"/collect", http.StatusFound)
		case "/moved":
			http.Redirect(w, r, "/here", http.StatusMovedPermanently)
		default:
			sameHost.Add(1)
			_, _ = w.Write([]byte("ok"))
		}
	}))
	t.Cleanup(origin.Close)
	g := newTestGate(t, rateLimit)
	send := func(path string, secrets []string) *Response {
		t.Helper()
		resp, err := g.send(tenantContext("t"), origin.Client(), Request{
			Integration: "workflow-test", URL: origin.URL + path, Attempts: 1,
			Header: http.Header{"X-Api-Key": {"KEY-123"}}, Secrets: secrets,
		}, sleepContext)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return resp
	}

	if resp := send("/away", []string{"KEY-123"}); resp.StatusCode != http.StatusFound || leaked.Load() != nil {
		t.Fatalf("status=%d leaked=%v, want the redirect returned and the key kept", resp.StatusCode, leaked.Load())
	}
	if resp := send("/moved", []string{"KEY-123"}); resp.StatusCode != http.StatusOK || sameHost.Load() != 1 {
		t.Fatalf("status=%d, want a redirect on the same host followed", resp.StatusCode)
	}
	if resp := send("/away", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want a request without a credential to follow the redirect", resp.StatusCode)
	}
}
