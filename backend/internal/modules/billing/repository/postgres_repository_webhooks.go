package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// ClaimWebhookEvent inserts the webhook row exactly once. The caller that
// receives claimed=true owns processing; concurrent deliveries see
// claimed=false, and alreadyProcessed reports a delivery that finished.
func (r *Repository) ClaimWebhookEvent(ctx context.Context, evt *types.StripeWebhookEvent) (claimed, alreadyProcessed bool, err error) {
	if evt.ID == "" {
		evt.ID = uuid.NewString()
	}
	var insertedID string
	err = r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO billing.stripe_webhook_events (id, event_id, source, event_type, api_version, tenant_id, payload)
		VALUES ($1, $2, 'erp', $3, NULLIF($4, ''), COALESCE(NULLIF($5, '')::uuid, kernel.system_tenant_id()), $6)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING id`,
		evt.ID, evt.StripeEventID, evt.EventType, evt.APIVersion, evt.TenantID, evt.Payload,
	).Scan(&insertedID)
	if err == nil {
		return true, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, false, logging.LogInfraErrorAndReturn(ctx, "billing.repo.claim_webhook_failed", "billing.repository.ClaimWebhookEvent", "insert", err)
	}

	// The row exists. A delivery that claimed it but never finished (its
	// processing failed) is reclaimed once its lease expires, so the event is
	// not wedged; UPDATE...RETURNING lets only one redelivery win.
	var processed bool
	err = r.Querier(ctx).QueryRow(ctx, `
		WITH reclaimed AS (
		  UPDATE billing.stripe_webhook_events SET received_at = NOW()
		   WHERE event_id = $1 AND NOT processed
		     AND received_at < NOW() - INTERVAL '5 minutes'
		  RETURNING id)
		SELECT EXISTS (SELECT 1 FROM reclaimed),
		       COALESCE((SELECT processed FROM billing.stripe_webhook_events WHERE event_id = $1), false)`,
		evt.StripeEventID,
	).Scan(&claimed, &processed)
	if err != nil {
		return false, false, logging.LogInfraErrorAndReturn(ctx, "billing.repo.reclaim_webhook_failed", "billing.repository.ClaimWebhookEvent", "reclaim", err)
	}
	return claimed, !claimed && processed, nil
}

// MarkWebhookProcessed records that the event was handled.
func (r *Repository) MarkWebhookProcessed(ctx context.Context, stripeEventID string) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE billing.stripe_webhook_events SET processed = TRUE, status = 'processed', processed_at = NOW()
		 WHERE event_id = $1`, stripeEventID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.mark_webhook_processed_failed", "billing.repository.MarkWebhookProcessed", "exec", err)
	}
	return nil
}
