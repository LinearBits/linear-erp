package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	testSendsPerWindow       = 5
	testSendWindow           = time.Minute
	testResponseExcerptBytes = 512
	maxTestEventLength       = 100
	// wildcardTestEvent is sent to a webhook subscribed to every event ("*")
	// when no event is picked.
	wildcardTestEvent = "webhook.test"
)

var testEventNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// SendTestWebhook posts a signed sample event to one webhook now, the way the
// delivery worker posts a real one (the same SSRF-safe client, headers and
// signature), and records the attempt in the webhook's log as a test. A test
// skips the retry queue and the endpoint's circuit breaker: a failed one is
// never retried and never counts toward putting the endpoint off.
func (s *DefaultWebhookService) SendTestWebhook(
	ctx context.Context,
	req types.SendTestWebhookRequest,
) (types.TestWebhookResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.SendTestWebhook")
	defer span.End()
	webhookID := strings.TrimSpace(req.WebhookID)
	if webhookID == "" {
		return types.TestWebhookResult{}, apperr.Validation("webhook_id is required")
	}
	hook, err := s.crudPort.Get(ctx, webhookEntity, webhookID)
	if apperr.IsNotFound(err) || (err == nil && hook == nil) {
		return types.TestWebhookResult{}, apperr.NotFound("webhook", webhookID)
	}
	if err != nil {
		return types.TestWebhookResult{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.test.get_failed", "webhooks.service.SendTestWebhook", "get", err)
	}
	scope, err := tenant.ResolveScope(ctx, crud.Stringify(hook["tenant_id"]), crud.Stringify(hook["company_id"]))
	if err != nil {
		return types.TestWebhookResult{}, err
	}
	subscribed, err := normalizeWebhookEvents(hook["events"])
	if err != nil {
		return types.TestWebhookResult{}, apperr.Validation(err.Error())
	}
	event, err := testEventFor(subscribed, req.Event)
	if err != nil {
		return types.TestWebhookResult{}, err
	}
	secret, err := s.resolveHookSecretForCtx(ctx, crud.Stringify(hook["secret"]))
	if err != nil {
		return types.TestWebhookResult{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.test.decrypt_secret_failed", "webhooks.service.SendTestWebhook", "decrypt_secret", err)
	}
	if secret == "" {
		return types.TestWebhookResult{}, apperr.Validation("This webhook has no signing secret. Delete it and add it again with one, then send a test.")
	}
	if err := s.allowTestSend(ctx, webhookID); err != nil {
		return types.TestWebhookResult{}, err
	}

	hookURL := crud.Stringify(hook["url"])
	payload := sampleTestPayload(scope.TenantID, scope.CompanyID, event, time.Now())
	body, err := json.Marshal(payload)
	if err != nil {
		return types.TestWebhookResult{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.test.marshal_failed", "webhooks.service.SendTestWebhook", "marshal_payload", err)
	}

	logID := uuid.New().String()
	start := time.Now()
	answer, sendErr := s.postSigned(ctx, signedPost{
		DeliveryID: logID, URL: hookURL, Secret: secret, Event: event, Body: body,
		Test: true, KeepBytes: testResponseExcerptBytes,
	})
	result := types.TestWebhookResult{
		Event:      event,
		LogID:      logID,
		StatusCode: answer.StatusCode,
		DurationMs: time.Since(start).Milliseconds(),
	}
	if sendErr != nil {
		result.ErrorKind, result.Error = classifyDeliveryError(sendErr)
		result.Error = redactSecretMaterial(result.Error)
	} else {
		result.Success = answer.StatusCode >= 200 && answer.StatusCode < 300
		result.ResponseBody, result.ResponseTruncated = responseExcerpt(answer.Body, answer.Truncated)
		if !result.Success {
			result.Error = fmt.Sprintf("The endpoint answered with HTTP %d; a delivery counts when it answers 2xx.", answer.StatusCode)
		}
	}

	if err := s.logDelivery(tenant.WithScope(ctx, scope.Scope), deliveryAttempt{
		ID: logID, WebhookID: webhookID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Event: event, URL: hookURL, StatusCode: answer.StatusCode, Success: result.Success,
		Attempt: 1, Error: result.Error, DurationMs: result.DurationMs, Test: true, Payload: payload,
	}); err != nil {
		result.LogID = ""
	}
	logging.LogAuditTrail(
		ctx, "webhook.test_sent", webhookEntity, webhookID, "test",
		slog.String("url_host", safeWebhookURL(hookURL)),
		slog.String("webhook_event", event),
		slog.Bool("success", result.Success),
		slog.Int("status_code", answer.StatusCode),
	)
	return result, nil
}

// allowTestSend holds each webhook to testSendsPerWindow tests a minute.
func (s *DefaultWebhookService) allowTestSend(ctx context.Context, webhookID string) error {
	if s.testSends == nil {
		return nil
	}
	allowed, err := s.testSends.Allow(ctx, "webhook_test_send:"+webhookID, testSendsPerWindow, testSendWindow)
	if err != nil {
		_ = logging.LogInfraErrorAndReturn(ctx, "webhooks.test.rate_limit_failed", "webhooks.service.SendTestWebhook", "rate_limit", err)
		return apperr.ServiceUnavailable("A test cannot be sent right now. Try again in a minute.")
	}
	if !allowed {
		return apperr.RateLimited(fmt.Sprintf(
			"This webhook has had %d tests in the last minute. Wait a minute, then send another.", testSendsPerWindow,
		))
	}
	return nil
}

// testEventFor picks the event a test sends: the one asked for, which the
// webhook must send (any well-formed name for a "*" webhook), or else its
// first subscribed event.
func testEventFor(subscribed []string, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		for _, event := range subscribed {
			if event != "*" {
				return event, nil
			}
		}
		return wildcardTestEvent, nil
	}
	if requested != "*" && slices.Contains(subscribed, requested) {
		return requested, nil
	}
	if slices.Contains(subscribed, "*") && len(requested) <= maxTestEventLength && testEventNameRe.MatchString(requested) {
		return requested, nil
	}
	return "", apperr.Validation(fmt.Sprintf("This webhook does not send %q. Pick one of the events it sends.", requested))
}

// sampleTestPayload has the shape of a real delivery, with "test": true and
// a made-up record, so a receiver can parse it and then ignore it.
func sampleTestPayload(tenantID, companyID, event string, now time.Time) map[string]any {
	entityID := "test_" + uuid.New().String()
	return map[string]any{
		"event":      event,
		"event_id":   "test_" + uuid.New().String(),
		"tenant_id":  tenantID,
		"company_id": companyID,
		"entity_id":  entityID,
		"timestamp":  now.UTC().Format(time.RFC3339),
		"test":       true,
		"payload": map[string]any{
			"id":   entityID,
			"note": "A test event sent from Webhooks. It is not a real record.",
		},
	}
}

// responseExcerpt is the start of a response body as text: invalid UTF-8
// (including a character cut at the limit) is dropped.
func responseExcerpt(body []byte, truncated bool) (string, bool) {
	text := strings.TrimSpace(strings.ToValidUTF8(string(body), ""))
	return redactSecretMaterial(text), truncated && text != ""
}
