package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ListDeadLetterLogs returns delivery logs that failed all retries.
func (s *DefaultWebhookService) ListDeadLetterLogs(
	ctx context.Context,
	req types.ListDeadLetterLogsRequest,
) (types.WebhookLogsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.ListDeadLetterLogs")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.WebhookLogsResponse{}, err
	}
	scopedCtx := tenant.WithScope(ctx, resolved.Scope)

	filters := map[string]any{"dead_letter": true, "tenant_id": resolved.TenantID}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	res := pagination.ResolveWithMax(req.Page, req.Size, 500)

	// Newest first, like a webhook's own log: a log's id is random.
	page, err := s.crudPort.QueryEntityPage(scopedCtx, webhookLogEntity, plugincaps.QueryPageParams{
		Filters: filters, Sort: "-created_at", Limit: res.Size, Offset: res.Offset, IncludeTotal: true,
	})
	if err != nil {
		return types.WebhookLogsResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.deadletter.list_failed", "webhooks.service.ListDeadLetterLogs", "list", err)
	}
	items := page.Items
	var total int64
	if page.Total != nil {
		total = *page.Total
	}

	logs := make([]types.WebhookLogRecord, 0, len(items))
	for _, it := range items {
		var l types.WebhookLogRecord
		b, err := json.Marshal(it)
		if err != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"webhooks.deadletter.marshal_log_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "webhooks.service.ListDeadLetterLogs"),
				slog.String(logging.FieldFailureStep, "marshal"),
			)
			continue
		}
		if err := json.Unmarshal(b, &l); err != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"webhooks.deadletter.corrupt_log_skipped",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "webhooks.service.ListDeadLetterLogs"),
				slog.String(logging.FieldFailureStep, "unmarshal"),
			)
			continue
		}
		logs = append(logs, l)
	}

	return types.WebhookLogsResponse{
		Items: logs,
		Total: int(total),
		Page:  int(res.Page),
		Size:  int(res.Size),
	}, nil
}

// RetryDeadLetter re-sends a dead-lettered delivery to its webhook's current
// URL, signed with its current secret. The webhook must be active and in the
// caller's company. Once the endpoint accepts it, it is no dead letter any
// more, so nobody sends it twice.
func (s *DefaultWebhookService) RetryDeadLetter(
	ctx context.Context,
	req types.RetryDeadLetterRequest,
) (types.WebhookActionResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.RetryDeadLetter")
	defer span.End()
	if req.LogID == "" {
		return types.WebhookActionResponse{}, apperr.Validation("log_id is required")
	}
	if _, loaded := s.deadLetterInFlight.LoadOrStore(req.LogID, struct{}{}); loaded {
		return types.WebhookActionResponse{}, apperr.Conflict("this dead-letter delivery is already being retried")
	}
	defer s.deadLetterInFlight.Delete(req.LogID)
	logRec, err := s.crudPort.Get(ctx, webhookLogEntity, req.LogID)
	if err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.deadletter.get_log_failed", "webhooks.service.RetryDeadLetter", "get_log", err)
	}
	if logRec == nil {
		return types.WebhookActionResponse{}, apperr.NotFound("webhook_log", req.LogID)
	}
	webhookID := crud.Stringify(logRec["webhook_id"])
	hook, err := s.crudPort.Get(ctx, webhookEntity, webhookID)
	if err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(ctx, "webhooks.deadletter.get_webhook_failed", "webhooks.service.RetryDeadLetter", "get_webhook", err)
	}
	if hook == nil {
		return types.WebhookActionResponse{}, apperr.NotFound("webhook", webhookID)
	}
	scope, err := tenant.ResolveScope(ctx, crud.Stringify(hook["tenant_id"]), crud.Stringify(hook["company_id"]))
	if err != nil {
		return types.WebhookActionResponse{}, err
	}
	scopedCtx := tenant.WithScope(ctx, scope.Scope)
	if crud.Stringify(logRec["tenant_id"]) != scope.TenantID {
		return types.WebhookActionResponse{}, apperr.NotFound("webhook_log", req.LogID)
	}
	if dl, _ := logRec["dead_letter"].(bool); !dl {
		return types.WebhookActionResponse{}, apperr.Validation("only a dead-letter delivery can be retried")
	}
	if hook["status"] != webhookStatusActive {
		return types.WebhookActionResponse{}, apperr.Validation("the webhook is disabled; enable it before retrying a delivery")
	}
	event := crud.Stringify(logRec["event"])
	payload := payloadSnapshot(logRec["payload_snapshot"])
	if event == "" || payload == nil {
		return types.WebhookActionResponse{}, apperr.Validation("the dead-letter entry has no event or payload to resend")
	}
	hookURL := crud.Stringify(hook["url"])
	secret, err := s.resolveHookSecretForCtx(scopedCtx, crud.Stringify(hook["secret"]))
	if err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(scopedCtx, "webhooks.deadletter.decrypt_secret_failed", "webhooks.service.RetryDeadLetter", "decrypt_secret", err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return types.WebhookActionResponse{}, logging.LogInfraErrorAndReturn(scopedCtx, "webhooks.deadletter.marshal_payload_failed", "webhooks.service.RetryDeadLetter", "marshal_payload", err)
	}

	start := time.Now()
	statusCode, deliveryErr := s.doHTTPDelivery(scopedCtx, req.LogID, hookURL, secret, event, body)
	success := deliveryErr == nil && statusCode >= 200 && statusCode < 300
	errMsg := ""
	if deliveryErr != nil {
		errMsg = deliveryErrorText(deliveryErr)
	} else if !success {
		errMsg = fmt.Sprintf("The endpoint answered with HTTP %d; a delivery counts when it answers 2xx.", statusCode)
	}
	_ = s.logDelivery(scopedCtx, deliveryAttempt{
		WebhookID: webhookID, TenantID: scope.TenantID, CompanyID: scope.CompanyID, Event: event, URL: hookURL,
		StatusCode: statusCode, Success: success, Attempt: 1, Error: errMsg,
		DurationMs: time.Since(start).Milliseconds(),
	})
	// A retry the endpoint did not accept is an answer, not a server fault:
	// it is reported with its reason (and logged above as a new attempt).
	if !success {
		return types.WebhookActionResponse{Success: false, Message: redactSecretMaterial(errMsg)}, nil
	}
	if _, err := s.crudPort.Update(ensureSystemScope(scopedCtx), webhookLogEntity, req.LogID, map[string]any{"dead_letter": false}); err != nil {
		// It has arrived, whatever the log says: asking for it again would send it again.
		_ = logging.LogInfraErrorAndReturn(ctx, "webhooks.deadletter.settle_failed", "webhooks.service.RetryDeadLetter", "update_log", err)
	}
	return types.WebhookActionResponse{Success: true, Message: "The endpoint accepted the delivery."}, nil
}

// payloadSnapshot reads the stored JSON payload of a dead-letter entry.
func payloadSnapshot(raw any) map[string]any {
	out, _ := conv.JSONObject(raw)
	return out
}
