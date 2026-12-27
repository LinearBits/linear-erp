package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// deliveryStore is the delivery queue's persistence (repository.Repository).
type deliveryStore interface {
	ListHooksForEvent(ctx context.Context, tenantID, companyID, event string) ([]map[string]any, error)
	EnqueueDeliveries(ctx context.Context, items []map[string]any) error
	ReleaseStaleProcessing(ctx context.Context, staleAfter time.Duration) error
	ClaimPendingQueueItems(ctx context.Context, limit int, waiting []string, tooOld time.Time) ([]map[string]any, error)
	ClaimPastBudget(ctx context.Context, limit int) ([]map[string]any, error)
}

func (s *DefaultWebhookService) releaseStaleProcessing(ctx context.Context) {
	if err := s.repo.ReleaseStaleProcessing(ctx, 2*time.Minute); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"webhook.queue.release_stale_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "webhooks.service.claimPendingQueueItems"),
			slog.String(logging.FieldFailureStep, "release_stale_processing"),
		)
	}
}

// deadLetterPastBudget closes deliveries that ran out of attempts through lost
// claims (their worker died each time): each gets a dead-letter log with its
// payload, like a delivery that failed its last attempt, and leaves the queue.
// A failed write leaves its claim for stale-lease recovery.
func (s *DefaultWebhookService) deadLetterPastBudget(ctx context.Context) {
	rows, err := s.repo.ClaimPastBudget(ctx, 50)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "webhook.queue.past_budget_list_failed", logging.ErrorAttr(err))
		return
	}
	for _, item := range rows {
		id, _ := item["id"].(string)
		tenantID, _ := item["tenant_id"].(string)
		companyID, _ := item["company_id"].(string)
		webhookID, _ := item["webhook_id"].(string)
		event, _ := item["event"].(string)
		url, _ := item["url"].(string)
		payload, _ := item["payload"].(map[string]any)
		rowCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "platform_admin"})
		if err := s.logDelivery(rowCtx, deliveryAttempt{
			WebhookID: webhookID, TenantID: tenantID, CompanyID: companyID, Event: event, URL: url,
			Attempt: conv.ToInt(item["attempts"]), DeadLetter: true, Payload: payload,
			Error: "The delivery was interrupted on every attempt (the server restarted or the worker stopped) and ran out of retries.",
		}); err != nil {
			continue
		}
		if _, err := s.crudPort.Delete(rowCtx, webhookQueueEntity, id); err != nil {
			logging.InfraEvent(rowCtx, slog.LevelError, "webhook.worker.queue_delete_failed",
				slog.String("queue_id", id), logging.ErrorAttr(err))
		}
	}
}

// processClaimedQueueItems runs the deliveries and returns how many were
// attempted. A delivery put off because its endpoint's breaker is open is not
// an attempt: counting it would keep the worker polling at full speed for a
// destination that is down.
func (s *DefaultWebhookService) processClaimedQueueItems(ctx context.Context, items []map[string]any) int {
	attempted := 0
	for _, item := range items {
		func(item map[string]any) {
			defer logging.Recover(ctx, "webhook.delivery_worker")
			if !s.processDelivery(ctx, item) {
				attempted++
			}
		}(item)
	}
	return attempted
}

func (s *DefaultWebhookService) logQueuePollFailure(ctx context.Context, err error) {
	logging.LogErrorEvent(ctx, "webhook.worker.queue_poll_failed", err)
}
