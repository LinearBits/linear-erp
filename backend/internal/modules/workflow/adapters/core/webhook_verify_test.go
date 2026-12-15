package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// verificationStatus is the one status each verification failure answers with.
var verificationStatus = map[apperr.Code]int{
	CodeSignatureMissing: http.StatusUnauthorized,
	CodeTimestampInvalid: http.StatusUnauthorized,
	CodeSignatureInvalid: http.StatusUnauthorized,
	CodeSecretMissing:    http.StatusConflict,
	CodeTriggerMismatch:  http.StatusNotFound,
}

// triggerErrorCode returns the machine code of a verification error ("" for
// nil) after checking that it carries the status of that code.
func triggerErrorCode(t *testing.T, err error) apperr.Code {
	t.Helper()
	if err == nil {
		return ""
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("verification error is not an AppError: %v", err)
	}
	want, known := verificationStatus[appErr.Code]
	if !known || appErr.Status != want {
		t.Fatalf("verification failure %s has status %d, want %d", appErr.Code, appErr.Status, want)
	}
	return appErr.Code
}

func TestVerifyWebhookSignature(t *testing.T) {
	body := []byte(`{"event":"sale.created"}`)
	secret := "whsec_test"
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	oldTS := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	futureTS := strconv.FormatInt(now.Add(10*time.Minute).Unix(), 10)
	bodyOnly := func() string {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		return "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}()

	tests := []struct {
		name    string
		secret  string
		sig, ts string
		want    apperr.Code
	}{
		{"valid timestamped signature", secret, hubSignature(secret, ts, body), ts, ""},
		{"empty secret fails closed", "", hubSignature(secret, ts, body), ts, CodeSecretMissing},
		// An HMAC keyed with the empty string is one anybody can compute.
		{"empty secret, request signed with the empty key", "", hubSignature("", ts, body), ts, CodeSecretMissing},
		{"missing signature", secret, "", ts, CodeSignatureMissing},
		{"missing timestamp", secret, hubSignature(secret, ts, body), "", CodeTimestampInvalid},
		{"body-only signature rejected", secret, bodyOnly, ts, CodeSignatureInvalid},
		{"stale timestamp", secret, hubSignature(secret, oldTS, body), oldTS, CodeTimestampInvalid},
		{"future timestamp", secret, hubSignature(secret, futureTS, body), futureTS, CodeTimestampInvalid},
		{"non-numeric timestamp", secret, hubSignature(secret, "abc", body), "abc", CodeTimestampInvalid},
		{"signature over another timestamp", secret, hubSignature(secret, oldTS, body), ts, CodeSignatureInvalid},
		{"signature with another secret", secret, hubSignature("other", ts, body), ts, CodeSignatureInvalid},
		{"invalid signature", secret, "sha256=deadbeef", ts, CodeSignatureInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			if tc.sig != "" {
				h.Set("X-Hub-Signature-256", tc.sig)
			}
			if tc.ts != "" {
				h.Set("X-Webhook-Timestamp", tc.ts)
			}
			if got := triggerErrorCode(t, verifyWebhookSignature(h, body, tc.secret, now)); got != tc.want {
				t.Fatalf("code = %q, want %q", got, tc.want)
			}
		})
	}
}

// BWC-307/331: public workflow trigger webhooks reject tampered payloads via HMAC-SHA256.
func TestBWC307_WebhookTriggerSignature_RejectsTamperedPayload(t *testing.T) {
	body := []byte(`{"event":"sale.created","amount":100}`)
	secret := "whsec_bwc307"
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)

	h := http.Header{}
	h.Set("X-Hub-Signature-256", hubSignature(secret, ts, body))
	h.Set("X-Webhook-Timestamp", ts)

	tampered := []byte(`{"event":"sale.created","amount":999}`)
	if got := triggerErrorCode(t, verifyWebhookSignature(h, tampered, secret, now)); got != CodeSignatureInvalid {
		t.Fatalf("tampered payload: code = %q, want %q", got, CodeSignatureInvalid)
	}
}
