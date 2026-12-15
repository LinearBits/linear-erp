package pluginkit

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSafeEgressDoRoundTrips(t *testing.T) {
	// safehttp blocks private IPs (its SSRF protection); allow them for this
	// localhost round-trip. Only honored inside Go test binaries.
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "pong")
	}))
	defer srv.Close()

	e := NewSafeEgress(5 * time.Second)
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := e.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("egress Do: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "pong" {
		t.Fatalf("body = %q, want pong", body)
	}
}
