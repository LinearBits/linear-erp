package captcha

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func testVerifier(t *testing.T, handler http.HandlerFunc) *Turnstile {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	v := NewTurnstile("site", "secret")
	v.endpoint = srv.URL
	v.client = srv.Client()
	return v
}

func TestTurnstileDisabledPasses(t *testing.T) {
	v := NewTurnstile("", "")
	if v.Enabled() || v.SiteKey() != "" {
		t.Fatal("verifier without a secret must be disabled")
	}
	if err := v.Verify(context.Background(), "", ""); err != nil {
		t.Fatalf("disabled verifier rejected: %v", err)
	}
}

func TestTurnstileVerify(t *testing.T) {
	v := testVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("secret") != "secret" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		if r.Form.Get("response") == "good" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	})
	ctx := context.Background()
	if err := v.Verify(ctx, "good", "203.0.113.1"); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	for _, token := range []string{"", "bad"} {
		if err := v.Verify(ctx, token, ""); !apperr.IsForbidden(err) {
			t.Fatalf("token %q: want forbidden, got %v", token, err)
		}
	}
}

func TestTurnstileFailsClosedWhenUnreachable(t *testing.T) {
	v := testVerifier(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	if err := v.Verify(context.Background(), "good", ""); err == nil || apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %v", err)
	}
}
