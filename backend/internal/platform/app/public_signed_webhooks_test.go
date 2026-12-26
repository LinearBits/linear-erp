package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsSignedWebhookRequest(t *testing.T) {
	const stripe = "/api/v1/public/billing/webhooks/stripe"
	for _, tc := range []struct {
		method, target string
		want           bool
	}{
		{http.MethodPost, "/api/v1/public/workflow/trigger/t1/workflows/w1", true},
		{http.MethodPost, "/api/v1/public/workflow/bot/telegram/t1/workflows/w1", true},
		{http.MethodPost, "/api/v1/public/workflow/email/t1/workflows/w1", true},
		{http.MethodGet, "/api/v1/public/workflow/trigger/t1/workflows/w1", false},
		{http.MethodPost, "/api/v1/public/workflow/share/token", false},
		{http.MethodPost, "/api/v1/workflow/tenants/t1/workflows/w1/execute", false},
		{http.MethodPost, "/api/v1/public/stop-emails/secret", true},
		{http.MethodPost, "/api/v1/public/stop-emails", false},
		{http.MethodPost, "/api/v1/public/text-replies/key", true},
		{http.MethodGet, "/api/v1/public/text-replies/key", false},
		{http.MethodPost, stripe, true},
		{http.MethodGet, stripe, false},
		{http.MethodPut, stripe, false},
		{http.MethodPost, stripe + "/", false},
		{http.MethodPost, stripe + "/extra", false},
		// Decodes to the Stripe path, but chi would route the encoded form.
		{http.MethodPost, "/api/v1/public/billing/webhooks/strip%65", false},
		{http.MethodPost, "/api/v1/billing/webhooks/stripe", false},
		{http.MethodPost, "/api/v1/public/auth/login", false},
	} {
		req := httptest.NewRequest(tc.method, tc.target, http.NoBody)
		if got := isSignedWebhookRequest(req); got != tc.want {
			t.Errorf("%s %s: got %v, want %v", tc.method, tc.target, got, tc.want)
		}
	}
}
