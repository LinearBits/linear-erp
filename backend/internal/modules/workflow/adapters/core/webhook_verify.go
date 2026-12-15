package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// webhookTimestampTolerance bounds how old (or far in the future) a signed
// request timestamp may be, so a captured request cannot be replayed later.
const webhookTimestampTolerance = 5 * time.Minute

// verifyWebhookSignature authenticates a call to the HTTP webhook of
// one workflow: X-Hub-Signature-256 must be "sha256=" + hex HMAC-SHA256(secret,
// "<X-Webhook-Timestamp>.<body>") and the timestamp (unix seconds) must lie
// within webhookTimestampTolerance of now.
//
// It fails closed: without a secret nobody is authenticated, whatever the
// request carries (an HMAC keyed with the empty string is computable by anyone).
func verifyWebhookSignature(h http.Header, body []byte, secret string, now time.Time) error {
	if secret == "" {
		return errSigningSecretMissing()
	}
	sig := h.Get("X-Hub-Signature-256")
	if sig == "" {
		return errSignatureMissing("X-Hub-Signature-256")
	}
	ts := strings.TrimSpace(h.Get("X-Webhook-Timestamp"))
	if !timestampFresh(ts, now) {
		return errTimestampInvalid("X-Webhook-Timestamp")
	}
	if !hmac.Equal([]byte(sig), []byte(hubSignature(secret, ts, body))) {
		return errSignatureInvalid()
	}
	return nil
}

// hubSignature is "sha256=" + hex HMAC-SHA256 over "<ts>.<body>".
func hubSignature(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func timestampFresh(ts string, now time.Time) bool {
	sec, err := strconv.ParseInt(strings.TrimSpace(ts), 10, 64)
	if err != nil {
		return false
	}
	d := now.Sub(time.Unix(sec, 0))
	return d <= webhookTimestampTolerance && d >= -webhookTimestampTolerance
}
