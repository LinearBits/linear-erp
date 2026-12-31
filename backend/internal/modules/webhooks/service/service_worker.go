package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	webhookWorkerPollMin = 2 * time.Second
	webhookWorkerPollMax = 30 * time.Second
)

// StartDeliveryWorker begins the background polling loop for the persistent webhook queue.
func (s *DefaultWebhookService) StartDeliveryWorker(ctx context.Context) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultWebhookService.StartDeliveryWorker")
	defer span.End()
	interval := webhookWorkerPollMin
	timer := time.NewTimer(interval)
	defer timer.Stop()

	logging.InfraEvent(ctx, slog.LevelInfo, "webhook.worker.started")

	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(ctx, slog.LevelInfo, "webhook.worker.stopped", slog.String("reason", "context_done"))
			return
		case <-s.workerStop:
			logging.InfraEvent(ctx, slog.LevelInfo, "webhook.worker.stopped", slog.String("reason", "manual_stop"))
			return
		case <-timer.C:
			processed := s.processQueue(ctx)
			if processed == 0 {
				interval = min(interval*2, webhookWorkerPollMax)
			} else {
				interval = webhookWorkerPollMin
			}
			timer.Reset(interval)
		}
	}
}

// StopDeliveryWorker signals the delivery worker goroutine to stop and ends
// the test-send limiter's sweeper. Idempotent and safe to call from a module
// Shutdown.
func (s *DefaultWebhookService) StopDeliveryWorker() {
	s.workerStopOnce.Do(func() {
		if s.workerStop != nil {
			close(s.workerStop)
		}
		if stopper, ok := s.testSends.(interface{ Stop() }); ok {
			stopper.Stop()
		}
	})
}

const (
	// deliveryWorkers deliveries run at once. One slow endpoint (each call may
	// take the full 10 s timeout) then holds one worker, not every workspace's
	// deliveries.
	deliveryWorkers = 8
	// deliveriesPerTick bounds one pass over the queue.
	deliveriesPerTick = 200
	// deliveryMaxAge is how long a delivery may wait in the queue behind an
	// endpoint whose circuit breaker stays open.
	deliveryMaxAge = 24 * time.Hour
)

// processQueue delivers what is due, with up to deliveryWorkers deliveries in
// flight, and returns how many were attempted. Each worker claims one row
// immediately before delivering it, so no claimed row ages toward its lease
// while it waits. It returns when every worker is done: a stop or shutdown
// lets the deliveries in flight finish and record their outcome.
func (s *DefaultWebhookService) processQueue(ctx context.Context) int {
	ctx = ensureSystemScope(ctx)
	s.releaseStaleProcessing(ctx)
	s.deadLetterPastBudget(ctx)

	workers := s.workers
	if workers <= 0 {
		workers = deliveryWorkers
	}
	var (
		wg        sync.WaitGroup
		remaining atomic.Int64
		attempted atomic.Int64
	)
	remaining.Store(deliveriesPerTick)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer logging.Recover(ctx, "webhook.delivery_worker")
			for remaining.Add(-1) >= 0 {
				if ctx.Err() != nil || s.stopping() {
					return
				}
				items, err := s.claimOne(ctx)
				if err != nil {
					s.logQueuePollFailure(ctx, err)
					return
				}
				if len(items) == 0 {
					return
				}
				attempted.Add(int64(s.processClaimedQueueItems(ctx, items)))
			}
		}()
	}
	wg.Wait()
	return int(attempted.Load())
}

// claimOne claims the next due delivery. The workers of this process take turns
// (claimMu): two claims racing for the same row do not wait for each other,
// the loser fails with a serialization error. Another replica can still win a
// row in between; that failure only means "taken", so the claim is repeated.
func (s *DefaultWebhookService) claimOne(ctx context.Context) ([]map[string]any, error) {
	s.claimMu.Lock()
	defer s.claimMu.Unlock()
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var items []map[string]any
		items, err = s.repo.ClaimPendingQueueItems(ctx, 1, s.breakers.waitingNow(), time.Now().Add(-deliveryMaxAge))
		if err == nil {
			return items, nil
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "40001" && pgErr.Code != "40P01") {
			return nil, err
		}
	}
	return nil, err
}

// stopping reports whether StopDeliveryWorker was called.
func (s *DefaultWebhookService) stopping() bool {
	select {
	case <-s.workerStop:
		return true
	default:
		return false
	}
}

// processDelivery delivers one claimed row and records the outcome. It reports
// true when the delivery was only put off because the endpoint's circuit
// breaker is open (no call was made, no attempt used).
func (s *DefaultWebhookService) processDelivery(ctx context.Context, item map[string]any) (deferred bool) {
	id, _ := item["id"].(string)
	webhookID, _ := item["webhook_id"].(string)
	tenantID, _ := item["tenant_id"].(string)
	companyID, _ := item["company_id"].(string)
	event, _ := item["event"].(string)
	url, _ := item["url"].(string)
	storedSecret, _ := item["secret"].(string)
	payload, _ := item["payload"].(map[string]any)
	if item["payload"] == nil {
		payload = map[string]any{}
	}
	attempts := conv.ToInt(item["attempts"])

	// The repository refuses a tenant-less write, so the delivery runs as a
	// system actor inside the queued row's tenant and company.
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "platform_admin"})

	// A webhook disabled or deleted after the event was queued gets nothing more.
	hook, active, err := s.currentWebhook(ctx, webhookID)
	if err != nil {
		// The row stays claimed; the stale-processing sweep retries it.
		logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.webhook_lookup_failed",
			slog.String("queue_id", id), logging.ErrorAttr(err))
		return
	}
	if !active {
		logging.InfraEvent(ctx, slog.LevelInfo, "webhook.worker.webhook_inactive_skip",
			slog.String("queue_id", id), slog.String("webhook_id", webhookID))
		if _, err := s.crudPort.Delete(ctx, webhookQueueEntity, id); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_delete_failed",
				slog.String("queue_id", id), logging.ErrorAttr(err))
		}
		return
	}
	// A queued delivery goes where the webhook points now, signed with its
	// current secret: an endpoint the owner moved away from, or a secret
	// rotated after a leak, must not keep getting the deliveries queued before.
	if current := strings.TrimSpace(conv.AsString(hook["url"])); current != "" {
		url = current
	}
	if current := conv.AsString(hook["secret"]); current != "" {
		storedSecret = current
	}

	// The queue row carries its webhook's retry budget.
	effectiveMaxRetries := clampRetryBudget(conv.ToInt(item["max_retries"]))

	// Decrypt the at-rest HMAC secret only at delivery time.
	secret, err := s.resolveHookSecretForCtx(ctx, storedSecret)
	if err != nil {
		// Bounded, recoverable failure: a decrypt error (rotated/missing key)
		// must not wedge the row in an infinite poll loop. Advance the attempt
		// counter so it retries (allowing recovery if the key is restored before
		// maxRetries) and drop it from the queue on the final attempt, mirroring
		// the delivery-failure handling below.
		isFinalFailure := attempts >= effectiveMaxRetries
		logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.secret_decrypt_failed",
			slog.String("queue_id", id), slog.Int("attempt", attempts+1),
			slog.Bool("final", isFinalFailure), logging.ErrorAttr(err))
		if isFinalFailure {
			if err := s.logDelivery(ctx, deliveryAttempt{
				WebhookID: webhookID, TenantID: tenantID, CompanyID: companyID, Event: event, URL: url,
				Attempt: attempts + 1, Error: "secret decrypt failed", DeadLetter: true, Payload: payload,
			}); err != nil {
				return
			}
			if _, derr := s.crudPort.Delete(ctx, webhookQueueEntity, id); derr != nil {
				logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_delete_failed",
					slog.String("queue_id", id), logging.ErrorAttr(derr))
			}
			return
		}
		update := map[string]any{
			"attempts":      attempts + 1,
			"next_retry_at": time.Now().Add(retryDelay(attempts)),
			"status":        "pending",
			"updated_at":    time.Now(),
		}
		if _, uerr := s.crudPort.Update(ctx, webhookQueueEntity, id, update); uerr != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_retry_update_failed",
				slog.String("queue_id", id), slog.Int("attempt", attempts+1), logging.ErrorAttr(uerr))
		}
		return
	}

	body, err := json.Marshal(payload)
	if err != nil {
		if _, err := s.crudPort.Delete(ctx, webhookQueueEntity, id); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_delete_failed",
				slog.String("queue_id", id), logging.ErrorAttr(err))
		}
		return
	}

	// Per-destination circuit breaker. Transport errors and 5xx responses count
	// as endpoint failures; everything else is a live endpoint, so a 4xx
	// misconfiguration does not trip it.
	start := time.Now()
	var statusCode int
	var deliveryErr error
	breakerErr := s.breakers.run(ctx, url, func(ctx context.Context) error {
		statusCode, deliveryErr = s.doHTTPDelivery(ctx, id, url, secret, event, body)
		return resilience.EndpointError(deliveryErr, statusCode)
	})
	if errors.Is(breakerErr, resilience.ErrCircuitOpen) {
		s.breakers.putOff(webhookID)
		// A deferral uses no attempt, so the retry budget alone never closes the
		// deliveries queued for an endpoint that stays down: they would pile up
		// for as long as the webhook exists. After deliveryMaxAge in the queue
		// one is recorded as a dead letter (with its payload, retryable from
		// the log) and leaves the queue.
		if queuedAt := conv.ToTime(item["created_at"]); !queuedAt.IsZero() && time.Since(queuedAt) > deliveryMaxAge {
			if err := s.logDelivery(ctx, deliveryAttempt{
				WebhookID: webhookID, TenantID: tenantID, CompanyID: companyID, Event: event, URL: url,
				Attempt: attempts + 1, DeadLetter: true, Payload: payload,
				Error: "The endpoint has not answered for a day; the delivery was not attempted again.",
			}); err != nil {
				return true
			}
			if _, derr := s.crudPort.Delete(ctx, webhookQueueEntity, id); derr != nil {
				logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_delete_failed",
					slog.String("queue_id", id), logging.ErrorAttr(derr))
			}
			return true
		}
		// The endpoint is considered dead: defer this delivery past the breaker
		// cooldown without consuming an attempt, back in the pending pool so the
		// claim query honors next_retry_at.
		logging.InfraEvent(ctx, slog.LevelWarn, "webhook.worker.breaker_open_skip",
			slog.String("queue_id", id), slog.String("webhook_event_type", event),
			slog.String("dest", safeWebhookURL(url)))
		update := map[string]any{
			"next_retry_at": time.Now().Add(breakerResetTimeout),
			"status":        "pending",
			"updated_at":    time.Now(),
		}
		if _, uerr := s.crudPort.Update(ctx, webhookQueueEntity, id, update); uerr != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_retry_update_failed",
				slog.String("queue_id", id), slog.String("webhook_event_type", event), logging.ErrorAttr(uerr))
		}
		return true
	}
	durationMs := time.Since(start).Milliseconds()

	success := deliveryErr == nil && statusCode >= 200 && statusCode < 300
	if success {
		s.breakers.takeBack(webhookID)
	}
	errMsg := ""
	if deliveryErr != nil {
		errMsg = deliveryErrorText(deliveryErr)
	} else if !success {
		errMsg = fmt.Sprintf("The endpoint answered with HTTP %d; a delivery counts when it answers 2xx.", statusCode)
	}

	// Log the attempt
	isFinalFailure := (attempts >= effectiveMaxRetries) && !success
	logErr := s.logDelivery(ctx, deliveryAttempt{
		WebhookID: webhookID, TenantID: tenantID, CompanyID: companyID, Event: event, URL: url,
		StatusCode: statusCode, Success: success, Attempt: attempts + 1, Error: errMsg,
		DurationMs: durationMs, DeadLetter: isFinalFailure, Payload: payload,
	})
	if isFinalFailure && logErr != nil {
		return
	}

	if success || isFinalFailure {
		// Delivery succeeded or reached max retries, remove from queue
		if _, err := s.crudPort.Delete(ctx, webhookQueueEntity, id); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_delete_failed",
				slog.String("queue_id", id), slog.String("webhook_event_type", event), logging.ErrorAttr(err))
		}
	} else {
		// Retry logic: update attempts and next_retry_at
		nextDelay := retryDelay(attempts)
		update := map[string]any{
			"attempts":      attempts + 1,
			"next_retry_at": time.Now().Add(nextDelay),
			"status":        "pending",
			"updated_at":    time.Now(),
		}
		if _, err := s.crudPort.Update(ctx, webhookQueueEntity, id, update); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "webhook.worker.queue_retry_update_failed",
				slog.String("queue_id", id), slog.String("webhook_event_type", event),
				slog.Int("attempt", attempts+1), logging.ErrorAttr(err))
		}
	}
	return false
}

// currentWebhook returns the webhook as it is now and whether it still exists
// and is active.
func (s *DefaultWebhookService) currentWebhook(ctx context.Context, id string) (map[string]any, bool, error) {
	hook, err := s.crudPort.Get(ctx, webhookEntity, id)
	if apperr.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return hook, hook != nil && hook["status"] == webhookStatusActive, nil
}
