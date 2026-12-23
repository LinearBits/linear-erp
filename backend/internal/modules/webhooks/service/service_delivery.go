package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DeliverWebhook sends an event payload to all matching webhooks for the given tenant.
func (s *DefaultWebhookService) DeliverWebhook(
	ctx context.Context,
	tenantID string,
	event string,
	payload map[string]any,
) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.DeliverWebhook")
	defer span.End()
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"webhook.delivery.skipped_missing_tenant",
			slog.String("webhook_event", event),
		)
		return nil
	}
	companyID := conv.AsString(payload["company_id"])
	enabled := true
	if s.pluginEnabled != nil {
		var err error
		// The outbox delivers without a company: the event's own is asked about.
		company := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
		if enabled, err = s.pluginEnabled(company, tenantID, "webhooks"); err != nil {
			return err
		}
	}
	if !enabled {
		logging.InfraEvent(
			ctx,
			slog.LevelDebug,
			"webhook.delivery.skipped_plugin_disabled",
			slog.String("webhook_event", event),
			slog.String("tenant_id", tenantID),
		)
		return nil
	}
	ctx = ensureSystemScope(ctx)

	hooks, err := s.repo.ListHooksForEvent(ctx, tenantID, companyID, event)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"webhook.delivery.list_failed",
			"webhook.service",
			"list_hooks",
			err,
		)
	}

	now := time.Now()
	queueItems := make([]map[string]any, 0, len(hooks))
	var deliveryErrors []error
	for _, hook := range hooks {
		hookURL, _ := hook["url"].(string)
		hookSecretStored, _ := hook["secret"].(string)
		hookSecret, err := s.resolveHookSecret(hookSecretStored)
		if err != nil {
			deliveryErrors = append(deliveryErrors, fmt.Errorf("resolve secret for webhook %s: %w", conv.AsString(hook["id"]), err))
			_ = logging.LogInfraErrorAndReturn(
				ctx,
				"webhook.delivery.secret_decrypt_failed",
				"webhook.service",
				"decrypt_secret",
				err,
			)
			continue
		}
		hookID, _ := hook["id"].(string)

		if hookURL == "" {
			continue
		}

		storedSecret, encErr := s.crypto.encrypt(hookSecret)
		if encErr != nil {
			deliveryErrors = append(deliveryErrors, fmt.Errorf("encrypt delivery secret for webhook %s: %w", hookID, encErr))
			_ = logging.LogInfraErrorAndReturn(
				ctx,
				"webhook.delivery.secret_encrypt_failed",
				"webhook.service",
				"encrypt_secret",
				encErr,
			)
			continue
		}
		if len(storedSecret) > 255 {
			deliveryErrors = append(deliveryErrors, fmt.Errorf("delivery secret for webhook %s exceeds the supported length", hookID))
			_ = logging.LogInfraErrorAndReturn(
				ctx,
				"webhook.delivery.secret_too_long",
				"webhook.service",
				"check_secret_length",
				fmt.Errorf("encrypted secret length %d exceeds queue column limit (255); skipping hook %s", len(storedSecret), hookID),
			)
			continue
		}

		queueItems = append(queueItems, map[string]any{
			"id":          deliveryQueueID(conv.AsString(payload["event_id"]), hookID),
			"webhook_id":  hookID,
			"tenant_id":   tenantID,
			"company_id":  companyID,
			"event":       event,
			"url":         hookURL,
			"secret":      storedSecret,
			"payload":     payload,
			"status":      "pending",
			"attempts":    0,
			"max_retries": clampRetryBudget(conv.ToInt(hook["max_retries"])),
			"created_at":  now,
		})
	}
	if len(queueItems) == 0 {
		return errors.Join(deliveryErrors...)
	}
	if err := s.repo.EnqueueDeliveries(ctx, queueItems); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "webhook.delivery.enqueue_failed", "webhook.service", "enqueue_batch", err)
	}
	return errors.Join(deliveryErrors...)
}

// deliveryQueueID is the queue row id for one event and hook. For a bus event
// it is derived from the event's stable id, so an outbox redelivery of the
// same event does not queue the webhook twice.
func deliveryQueueID(eventID, hookID string) string {
	if eventID == "" {
		return uuid.New().String()
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("webhook-delivery\x00"+eventID+"\x00"+hookID)).String()
}

// SubscribeToEventBus registers a wildcard handler that queues a delivery
// row per matching webhook. A listing or enqueue failure is returned so the
// outbox retries this subscriber; the worker then performs the HTTP calls.
// The payload carries event_id (stable across redeliveries) for receivers to
// dedupe on.
func (s *DefaultWebhookService) SubscribeToEventBus() {
	s.eventBus.Subscribe("*", "webhooks.delivery", func(ctx context.Context, evt events.Event) error {
		tenantID := strings.TrimSpace(evt.TenantID)
		if tenantID == "" {
			return nil
		}
		return s.DeliverWebhook(ctx, tenantID, string(evt.Type), map[string]any{
			"event":      string(evt.Type),
			"event_id":   evt.DedupKey,
			"tenant_id":  tenantID,
			"company_id": evt.CompanyID,
			"entity_id":  evt.EntityID,
			"timestamp":  evt.Timestamp.Format(time.RFC3339),
			// The receiver is an outside URL and the body is stored on the
			// delivery row: neither was checked for pay or credential access.
			"payload": entitypolicy.OutboundEventPayload(string(evt.Type), evt.Payload),
		})
	})
}

func (s *DefaultWebhookService) doHTTPDelivery(
	ctx context.Context,
	deliveryID, webhookURL, secret, event string,
	body []byte,
) (int, error) {
	answer, err := s.postSigned(ctx, signedPost{
		DeliveryID: deliveryID, URL: webhookURL, Secret: secret, Event: event, Body: body,
	})
	return answer.StatusCode, err
}

// signedPost is one signed delivery request. KeepBytes > 0 keeps the start of
// the response body (a test send shows it).
type signedPost struct {
	DeliveryID string
	URL        string
	Secret     string
	Event      string
	Body       []byte
	Test       bool
	KeepBytes  int
}

type postAnswer struct {
	StatusCode int
	Body       []byte
	Truncated  bool
}

// rejectedURLError is a delivery refused before any request because its
// address failed ValidateWebhookURL.
type rejectedURLError struct{ err error }

func (e *rejectedURLError) Error() string { return "webhook url rejected: " + e.err.Error() }
func (e *rejectedURLError) Unwrap() error { return e.err }

func (s *DefaultWebhookService) postSigned(ctx context.Context, p signedPost) (postAnswer, error) {
	if p.DeliveryID == "" {
		return postAnswer{}, errors.New("webhook delivery id is required")
	}
	if p.Secret == "" {
		return postAnswer{}, errors.New("webhook has no signing secret")
	}
	// Keep the original URL so TLS verifies the certificate against the real
	// hostname (SNI) and virtual hosts get the right Host header; the
	// SafeHTTPClient dialer pins the connection to a validated public IP.
	if _, err := ValidateWebhookURL(p.URL); err != nil {
		return postAnswer{}, &rejectedURLError{err: err}
	}

	reqCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.URL, bytes.NewReader(p.Body))
	if err != nil {
		return postAnswer{}, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Webhook-Event", p.Event)
	req.Header.Set("X-Webhook-Delivery", p.DeliveryID)
	if p.Test {
		req.Header.Set("X-Webhook-Test", "true")
	}
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	req.Header.Set("X-Webhook-Timestamp", timestamp)

	// The signature covers timestamp + body so receivers can reject replays
	// (accept timestamps within five minutes of their clock).
	sig := computeHMACSHA256WithTimestamp(p.Secret, timestamp, p.Body)
	req.Header.Set("X-Webhook-Signature", "sha256="+sig)

	resp, err := s.client.Do(req)
	if err != nil {
		return postAnswer{}, err
	}
	defer resp.Body.Close()
	answer := postAnswer{StatusCode: resp.StatusCode}
	if p.KeepBytes > 0 {
		kept, _ := io.ReadAll(io.LimitReader(resp.Body, int64(p.KeepBytes)+1))
		if len(kept) > p.KeepBytes {
			kept, answer.Truncated = kept[:p.KeepBytes], true
		}
		answer.Body = kept
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseDrainBytes))

	return answer, nil
}

// Why a delivery request got no answer, as a test send reports it.
const (
	failureTimeout = "timeout"
	failureDNS     = "dns"
	failureTLS     = "tls"
	failureRefused = "refused"
	failureBlocked = "blocked"
	failureAddress = "address"
	failureNetwork = "network"
)

// deliveryErrorText is what the delivery log shows for a request that got no
// answer, in words for whoever owns the endpoint rather than Go's own
// (`Post "http://…": context deadline exceeded`).
func deliveryErrorText(err error) string {
	_, text := classifyDeliveryError(err)
	return text
}

func classifyDeliveryError(err error) (kind, text string) {
	timeout := fmt.Sprintf("The endpoint did not answer within %d seconds.", int(deliveryTimeout.Seconds()))
	blocked := "The endpoint's address is on a private network; deliveries go to public addresses only."
	var dnsErr *net.DNSError
	var rejected *rejectedURLError
	if errors.As(err, &rejected) {
		switch {
		case errors.As(err, &dnsErr):
			return failureDNS, "The endpoint's host name could not be found; check the spelling of the address."
		case isPrivateAddressError(err):
			return failureBlocked, blocked
		}
		return failureAddress, "This endpoint cannot be used: " + rejected.err.Error() + "."
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return failureTimeout, timeout
		}
		err = urlErr.Err
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return failureTimeout, timeout
	case errors.Is(err, safehttp.ErrBlockedAddress):
		return failureBlocked, blocked
	case errors.As(err, &dnsErr):
		return failureDNS, "The endpoint's host name could not be found; check the spelling of the address."
	case errors.Is(err, syscall.ECONNREFUSED):
		return failureRefused, "The endpoint refused the connection; check that its server is running and listening on that port."
	}
	if reason, ok := tlsFailure(err); ok {
		return failureTLS, "The secure (HTTPS) connection failed: " + reason + "."
	}
	return failureNetwork, "Could not reach the endpoint: " + err.Error()
}

// tlsFailure says, in words, why a TLS handshake failed.
func tlsFailure(err error) (string, bool) {
	var unknownCA x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var header tls.RecordHeaderError
	var verify *tls.CertificateVerificationError
	var alert tls.AlertError
	switch {
	case errors.As(err, &unknownCA):
		return "the endpoint's certificate is not signed by a trusted authority (it may be self-signed)", true
	case errors.As(err, &hostname):
		return "the endpoint's certificate is for a different host name", true
	case errors.As(err, &invalid):
		if invalid.Reason == x509.Expired {
			return "the endpoint's certificate has expired or is not valid yet", true
		}
		return "the endpoint's certificate is not valid", true
	case errors.As(err, &header):
		return "the endpoint did not answer over HTTPS; check whether its address should start with http://", true
	case errors.As(err, &verify):
		return "the endpoint's certificate could not be verified", true
	case errors.As(err, &alert):
		return "the endpoint ended the handshake (" + alert.Error() + ")", true
	}
	return "", false
}

// deliveryAttempt is one delivery attempt as written to webhook_logs.
type deliveryAttempt struct {
	// ID is the log row id; empty means a new one.
	ID         string
	WebhookID  string
	TenantID   string
	CompanyID  string
	Event      string
	URL        string
	StatusCode int
	Success    bool
	Attempt    int
	Error      string
	DurationMs int64
	// DeadLetter marks the final failed attempt; its payload is kept so the
	// delivery can be retried.
	DeadLetter bool
	// Test marks a test send: its payload is kept to show what was sent, and
	// it counts as no delivery failure.
	Test    bool
	Payload map[string]any
}

func (s *DefaultWebhookService) logDelivery(ctx context.Context, a deliveryAttempt) error {
	ctx = ensureSystemScope(ctx)
	id := a.ID
	if id == "" {
		id = uuid.New().String()
	}
	entry := map[string]any{
		"id":            id,
		"webhook_id":    a.WebhookID,
		"tenant_id":     a.TenantID,
		"event":         a.Event,
		"url":           a.URL,
		"status_code":   a.StatusCode,
		"success":       a.Success,
		"attempt":       a.Attempt,
		"error_message": redactSecretMaterial(a.Error),
		"duration_ms":   a.DurationMs,
		"created_at":    time.Now(),
	}
	if a.CompanyID != "" {
		entry["company_id"] = a.CompanyID
	}
	if !a.Success && !a.Test {
		observability.RecordWebhookDeliveryFailure()
	}
	if a.Test {
		entry["is_test"] = true
		if a.Payload != nil {
			entry["payload_snapshot"] = a.Payload
		}
	}
	if a.DeadLetter {
		entry["dead_letter"] = true
		if a.Payload != nil {
			entry["payload_snapshot"] = a.Payload
		}
	}
	if _, err := s.crudPort.Create(ctx, webhookLogEntity, entry); err != nil {
		_ = logging.LogInfraErrorAndReturn(
			ctx,
			"webhook.delivery.log_persist_failed",
			"webhook.service",
			"persist_log",
			err,
		)
		return err
	}
	return nil
}

func computeHMACSHA256WithTimestamp(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
