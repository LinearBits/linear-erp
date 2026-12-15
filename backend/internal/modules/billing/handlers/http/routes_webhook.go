package billinghttp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// ---------------------------------------------------------------------------
// Stripe Webhook (public)
// ---------------------------------------------------------------------------

// HandleStripeWebhook handles POST /api/v1/billing/webhooks/stripe.
// This is a public endpoint; Stripe sends events here directly. The handler
// reads the body, verifies the signature, and delegates all processing to the
// billing service.
func (h *Routes) HandleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "billing", "stripe_webhook")

	// Read the full body. Stripe events (e.g. invoices with many line items or
	// large metadata) routinely exceed 64KB; truncating would break HMAC
	// signature verification and JSON parsing, silently dropping real events.
	// Cap generously to bound memory while accommodating Stripe's largest events.
	const maxWebhookBody = 1 << 20 // 1 MiB
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		logging.InfraEvent(
			r.Context(),
			slog.LevelWarn,
			"billing.webhook.read_body_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.HandleStripeWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		if strings.Contains(err.Error(), "request body too large") {
			platformhttp.RespondError(w, r, apperr.PayloadTooLarge("request body too large"))
			return
		}
		platformhttp.RespondError(w, r, apperr.Internal("failed to read request body", err))
		return
	}

	// The signing secret authenticates this public endpoint: without it no
	// event is accepted, so nobody can POST forged billing events.
	if h.stripeWebhookSecret == "" {
		logging.InfraEvent(
			r.Context(),
			slog.LevelError,
			"billing.webhook.secret_unconfigured",
			slog.String("reason", "STRIPE_WEBHOOK_SECRET is empty"),
			slog.String(logging.FieldFailureLocation, "billing.HandleStripeWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("billing webhooks are not configured"))
		return
	}
	sigHeader := r.Header.Get("Stripe-Signature")
	if err := verifyStripeSignature(body, sigHeader, h.stripeWebhookSecret, 5*time.Minute); err != nil {
		logging.InfraEvent(
			r.Context(),
			slog.LevelWarn,
			"billing.webhook.signature_verification_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.HandleStripeWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid webhook signature"))
		return
	}

	// Delegate parsing, idempotency, dispatch, and persistence to the service.
	retry, err := h.svc.ProcessWebhook(r.Context(), body)
	if err != nil {
		logging.InfraEvent(
			r.Context(),
			slog.LevelError,
			"billing.webhook.process_failed",
			logging.ErrorAttr(err),
			slog.Bool("retry", retry),
			slog.String(logging.FieldFailureLocation, "billing.HandleStripeWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)
		if retry {
			platformhttp.RespondError(w, r, apperr.Internal("webhook processing failed", err))
			return
		}
	}

	w.WriteHeader(http.StatusOK)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

var (
	ErrNoSignatureHeader = errors.New("missing Stripe-Signature header")
	ErrInvalidSignature  = errors.New("invalid Stripe signature")
	ErrTooOld            = errors.New("Stripe-Signature timestamp is too old")
)

// verifyStripeSignature verifies that the Stripe webhook request payload has not been tampered with.
// It parses the Stripe-Signature header, extracts the timestamp (t) and signature (v1),
// computes the HMAC-SHA256 hash using the secret key, and compares it in constant time.
func verifyStripeSignature(payload []byte, sigHeader string, secret string, tolerance time.Duration) error {
	if sigHeader == "" {
		return ErrNoSignatureHeader
	}

	var timestampStr string
	var signatures []string

	pairs := strings.Split(sigHeader, ",")
	for _, pair := range pairs {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "t" {
			timestampStr = val
		} else if key == "v1" {
			signatures = append(signatures, val)
		}
	}

	if timestampStr == "" || len(signatures) == 0 {
		return ErrInvalidSignature
	}

	timestampInt, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return ErrInvalidSignature
	}

	timestamp := time.Unix(timestampInt, 0)

	if tolerance > 0 {
		diff := time.Since(timestamp)
		if diff < 0 {
			diff = -diff
		}
		if diff > tolerance {
			return ErrTooOld
		}
	}

	macPayload := []byte(timestampStr + "." + string(payload))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(macPayload)
	expectedMAC := mac.Sum(nil)

	for _, sig := range signatures {
		sigBytes, err := hex.DecodeString(sig)
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare(sigBytes, expectedMAC) == 1 {
			return nil
		}
	}

	return ErrInvalidSignature
}
