package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// deliveredSubscribers returns the subscribers that already handled outbox
// row id on an earlier attempt (on any replica). A read failure returns none:
// every subscriber runs again, which at-least-once delivery allows.
func (o *PostgresOutbox) deliveredSubscribers(ctx context.Context, id string) map[string]bool {
	rows, err := typedrepo.Querier(ctx, o.db).Query(ctx,
		`SELECT subscriber FROM `+outboxDeliveriesTable+` WHERE outbox_id = $1`, id)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "outbox.delivered_subscribers.read_failed",
			slog.String("outbox_id", id), logging.ErrorAttr(err))
		return nil
	}
	defer rows.Close()
	done := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "outbox.delivered_subscribers.scan_failed",
				slog.String("outbox_id", id), logging.ErrorAttr(err))
			return nil
		}
		done[name] = true
	}
	if err := rows.Err(); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "outbox.delivered_subscribers.rows_failed",
			slog.String("outbox_id", id), logging.ErrorAttr(err))
		return nil
	}
	return done
}

// bookkeepingContext is the context for recording what a dispatch that has
// already run did (delivered, which subscribers handled it, when to retry). It
// outlives a shutdown that cancels the poller, so a stopping replica does not
// leave a delivered row to be delivered again once its claim lapses.
func bookkeepingContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), outboxBookkeepingTimeout)
}

// recordDeliveredSubscribers persists the subscribers that handled outbox row
// id, outside the delivery transaction so the record survives a failed row.
// A write failure only costs those subscribers a repeat run on retry.
func (o *PostgresOutbox) recordDeliveredSubscribers(ctx context.Context, id, tenantID string, names []string) {
	if len(names) == 0 {
		return
	}
	ctx, cancel := bookkeepingContext(ctx)
	defer cancel()
	if _, err := typedrepo.Querier(ctx, o.db).Exec(ctx,
		`INSERT INTO `+outboxDeliveriesTable+` (outbox_id, subscriber, tenant_id)
		 SELECT $1, name, $3 FROM unnest($2::text[]) AS name
		 ON CONFLICT DO NOTHING`, id, names, tenantID); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "outbox.delivered_subscribers.write_failed",
			slog.String("outbox_id", id), logging.ErrorAttr(err))
	}
}

// outboxRetryDelay is the backoff before attempt+1 of a failed row.
func outboxRetryDelay(attempts int) time.Duration {
	d := outboxRetryBaseDelay
	for i := 1; i < attempts && d < outboxRetryMaxDelay; i++ {
		d *= 2
	}
	return min(d, outboxRetryMaxDelay)
}

// releaseForRetry shortens the claim on a row whose delivery failed so it is
// retried after an exponential backoff instead of after the full lease.
func (o *PostgresOutbox) releaseForRetry(ctx context.Context, row pendingOutboxRow) {
	delay := outboxRetryDelay(row.attempts)
	ctx, cancel := bookkeepingContext(ctx)
	defer cancel()
	if _, err := typedrepo.Querier(ctx, o.db).Exec(ctx,
		`UPDATE `+outboxTable+` SET claimed_until = NOW() + make_interval(secs => $3)
		 WHERE id = $1 AND claimed_until = $2 AND delivered_at IS NULL`,
		row.id, row.claimedUntil, delay.Seconds(),
	); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "outbox.release_for_retry.failed",
			slog.String("outbox_id", row.id), logging.ErrorAttr(err))
	}
}

// The lease stamp changes on every claim, including after a dead-letter replay
// that resets attempts. A worker finishing late must not change the new claim.
const markClaimDeliveredSQL = `UPDATE ` + outboxTable + `
	SET delivered_at = NOW() WHERE id = $1 AND claimed_until = $2 AND delivered_at IS NULL`

// moveToDead copies the row to event_outbox_dead, with the subscribers that
// already handled it, and marks the original delivered so the poison event no
// longer blocks future polls. The original is marked delivered only when the
// dead-letter copy is written in the same transaction, so the payload is never
// in neither table. The dead-letter counter is incremented for alerting.
func (o *PostgresOutbox) moveToDead(ctx context.Context, tx pgx.Tx, row pendingOutboxRow, reason error) bool {
	tag, err := tx.Exec(ctx, markClaimDeliveredSQL, row.id, row.claimedUntil)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.poison.mark_delivered_failed",
			slog.String("outbox_id", row.id),
			logging.ErrorAttr(err),
		)
		return false
	}
	if tag.RowsAffected() == 0 {
		return false
	}
	// An event that was dead-lettered, replayed and has failed again already
	// has a row here (one per source event), acknowledged by the replay. That
	// row is reopened: left acknowledged, the event would be marked delivered
	// below and show in no list at all.
	deadSQL := `INSERT INTO ` + outboxDeadTable + ` (id, source_id, event_type, tenant_id, company_id, entity_id,
			schema_version, payload_json, dedup_key, delivered_subscribers, failed_at, failure_reason)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9,
			ARRAY(SELECT subscriber FROM ` + outboxDeliveriesTable + ` WHERE outbox_id = $2 ORDER BY subscriber),
			NOW(), $10)
		ON CONFLICT (source_id) DO UPDATE SET
			acknowledged_at = NULL,
			failed_at = NOW(),
			failure_reason = EXCLUDED.failure_reason,
			delivered_subscribers = EXCLUDED.delivered_subscribers,
			dedup_key = EXCLUDED.dedup_key`
	if _, err := tx.Exec(
		ctx, deadSQL,
		uuid.New().String(), row.id, row.eventType, row.tenantID, row.companyID, row.entityID,
		row.schemaVersion, row.payloadJSON, row.dedupKey, reason.Error(),
	); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.dead_letter.insert_failed",
			slog.String("outbox_id", row.id),
			slog.String("event_type", row.eventType),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureStep, "dead_letter_insert"),
			slog.Bool(logging.FieldRetryable, true),
		)
		return false
	}
	logging.InfraEvent(
		ctx, slog.LevelWarn, "outbox.dead_letter.moved",
		slog.String("outbox_id", row.id),
		slog.String("event_type", row.eventType),
		slog.String("failure_reason", reason.Error()),
	)
	recordDeadLettered(row.eventType)

	return true
}

func (o *PostgresOutbox) emitBacklogMetrics(ctx context.Context) {
	if count, oldestSeconds, err := o.BacklogStats(ctx); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.backlog_metrics.failed",
			logging.ErrorAttr(err),
			slog.Bool(logging.FieldRetryable, true),
		)
	} else {
		setBacklogGauges(count, oldestSeconds)
	}

	if deadCount, err := o.DeadLetterStatus(ctx); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.dead_letter_metrics.failed",
			logging.ErrorAttr(err),
			slog.Bool(logging.FieldRetryable, true),
		)
	} else {
		setDeadLetterSize(deadCount)
	}
}

// shouldThrottlePollWithThreshold reports whether the undelivered backlog
// exceeds threshold and polling should pause briefly.
func (o *PostgresOutbox) shouldThrottlePollWithThreshold(ctx context.Context, threshold int64) (bool, int64) {
	count, _, err := o.BacklogStats(ctx)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.backpressure_check.failed",
			logging.ErrorAttr(err),
			slog.Bool(logging.FieldRetryable, true),
		)
		return false, 0
	}
	return count > threshold, count
}

// RunPoller runs PollAndDeliver in a loop until ctx is cancelled.
// On consecutive poll errors the sleep interval doubles (capped at 5× base) to
// avoid log-flooding during sustained DB outages.
func (o *PostgresOutbox) RunPoller(ctx context.Context, bus *events.Bus, interval time.Duration, batchSize int) {
	o.RunPollerWithConfig(ctx, bus, DefaultPollerConfig(interval, batchSize))
}
