package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// A receiver verifies a delivery as documented: HMAC-SHA256 over
// "<X-Webhook-Timestamp>.<body>" with the webhook's secret, and rejects a
// timestamp outside its replay window.
func TestDoHTTPDelivery_ReceiverCanVerifySignature(t *testing.T) {
	const secret = "whsec-0123456789abcdef"
	verified := make(chan bool, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-Webhook-Timestamp")
		sent, err := strconv.ParseInt(ts, 10, 64)
		fresh := err == nil && time.Since(time.Unix(sent, 0)).Abs() < 5*time.Minute
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		verified <- fresh && hmac.Equal([]byte(want), []byte(r.Header.Get("X-Webhook-Signature")))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	svc := testDeliveryService(&stubWebhookRepo{}, srv)
	code, err := svc.doHTTPDelivery(context.Background(), "delivery-1", "https://8.8.8.8/hook", secret, "invoice.overdue", []byte(`{"event":"invoice.overdue"}`))
	if err != nil || code != http.StatusNoContent {
		t.Fatalf("status=%d err=%v", code, err)
	}
	if !<-verified {
		t.Fatal("the receiver could not verify the signature with the shared secret")
	}
}
