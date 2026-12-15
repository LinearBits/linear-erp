package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// A delivery queued before the owner moved the webhook to a new endpoint and
// rotated its secret goes to the new endpoint, signed with the new secret.
func TestProcessDelivery_UsesWebhookCurrentURLAndSecret(t *testing.T) {
	hook := activeHook()
	hook["url"] = "https://8.8.4.4/new-hook"
	hook["secret"] = mustEncrypt(testCrypto, "rotated-secret-0123456789")
	repo := &stubWebhookRepo{getItem: hook}
	var gotURL, gotSig, gotTS string
	var gotBody []byte
	svc := &DefaultWebhookService{
		crudPort: repo,
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotURL = req.URL.String()
			gotSig = req.Header.Get("X-Webhook-Signature")
			gotTS = req.Header.Get("X-Webhook-Timestamp")
			gotBody, _ = io.ReadAll(req.Body)
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})},
		crypto:   testCrypto,
		breakers: newBreakerRegistry(),
	}
	svc.processDelivery(context.Background(), map[string]any{
		"id": "q1", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1", "event": "e",
		"url": "https://8.8.8.8/old-hook", "secret": testEncryptedSecret,
		"payload": map[string]any{"a": 1}, "attempts": 0, "max_retries": 4,
	})
	if gotURL != "https://8.8.4.4/new-hook" {
		t.Fatalf("delivered to %q, want the webhook's current URL", gotURL)
	}
	if want := "sha256=" + computeHMACSHA256WithTimestamp("rotated-secret-0123456789", gotTS, gotBody); gotSig != want {
		t.Fatalf("signature %q was not made with the webhook's current secret", gotSig)
	}
	if repo.lastCreated["url"] != "https://8.8.4.4/new-hook" {
		t.Fatalf("delivery log url = %v, want the endpoint actually called", repo.lastCreated["url"])
	}
}
