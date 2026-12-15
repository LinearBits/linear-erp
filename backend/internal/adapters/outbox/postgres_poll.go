package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// PollAndDeliver fetches up to limit undelivered events and delivers each one in its
// own short transaction. This prevents a long-running bus.Publish call from holding
// a database transaction (and its locks) open across the entire batch.
//
// Each cycle claims one row (a short transaction that stamps a lease on it and
// bumps its attempt counter), publishes it outside any transaction, then marks
// it delivered. A failed row is released with an exponential backoff and, once
// it has used maxPoisonAttempts, moved to the dead-letter table
// (event_outbox_dead) if that table exists, then marked delivered so it does
// not block future polls.
//
// Note: Each event delivery is atomic (commit/rollback happens per-event), but the overall
// batch is not transactional. A crash after N-1 deliveries still leaves event N undelivered
// (not lost); the poller will retry it on the next cycle. This design prevents long-held
// locks and avoids lost events, at the cost of potential re-delivery on crashes.
func (o *PostgresOutbox) PollAndDeliver(ctx context.Context, bus *events.Bus, limit int) (int, error) {
	delivered, _, err := o.pollAndDeliver(ctx, bus, limit)
	return delivered, err
}

func (o *PostgresOutbox) pollAndDeliver(ctx context.Context, bus *events.Bus, limit int) (delivered, claimedCount int, err error) {
	if limit <= 0 {
		limit = 50
	}
	pool, err := o.transactionalPool(ctx, "PollAndDeliver")
	if err != nil {
		return 0, 0, err
	}

	for i := 0; i < limit; i++ {
		if ctx.Err() != nil {
			return delivered, claimedCount, ctx.Err()
		}
		claimed, ok, err := o.deliverOne(ctx, pool, bus)
		if err != nil {
			return delivered, claimedCount, err
		}
		if !claimed {
			break // no more rows
		}
		claimedCount++
		if ok {
			delivered++
		}
	}
	return delivered, claimedCount, nil
}

// PurgeDelivered deletes outbox rows that were delivered before olderThan, reclaiming
// space and keeping the undelivered-row scan fast. It only ever touches rows with a
// non-NULL delivered_at, so it cannot race with delivery (those rows are terminal).
// Returns the number of rows deleted.
func (o *PostgresOutbox) PurgeDelivered(ctx context.Context, olderThan time.Time) (int64, error) {
	q := typedrepo.Querier(ctx, o.db)
	tag, err := q.Exec(
		ctx,
		`DELETE FROM `+outboxTable+` WHERE delivered_at IS NOT NULL AND delivered_at < $1`,
		olderThan,
	)
	if err != nil {
		return 0, annotateOutboxErr(err)
	}
	return tag.RowsAffected(), nil
}

// deliverOne claims and delivers a single outbox event. claimed is false when
// no row is available; delivered reports whether the claimed row reached a
// terminal state (delivered or dead-lettered).
func (o *PostgresOutbox) deliverOne(ctx context.Context, pool db.Pool, bus *events.Bus) (claimed, delivered bool, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx) //nolint:errcheck
		}
	}()

	batch, err := o.loadPendingRows(ctx, tx, 1)
	if err != nil {
		_ = tx.Rollback(ctx)
		committed = true // suppress double-rollback in defer
		return false, false, annotateOutboxErr(err)
	}
	if len(batch) == 0 {
		_ = tx.Rollback(ctx)
		committed = true
		return false, false, nil
	}
	row := batch[0]
	if err := tx.Commit(ctx); err != nil {
		return false, false, err
	}
	committed = true
	delivered, err = o.finishClaimedDelivery(ctx, pool, bus, row)
	return true, delivered, err
}

func (o *PostgresOutbox) finishClaimedDelivery(
	ctx context.Context,
	pool db.Pool,
	bus *events.Bus,
	row pendingOutboxRow,
) (bool, error) {
	id, eventType, tenantID, companyID := row.id, row.eventType, row.tenantID, row.companyID
	payloadJSON := row.payloadJSON
	if !isValidTenantContextValue(tenantID) {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.dispatch.rejected_invalid_tenant",
			slog.String("outbox_id", id),
			slog.String("event_type", eventType),
			slog.String("tenant_id", tenantID),
		)
		return o.deadLetterClaimed(ctx, pool, row, fmt.Errorf("invalid or missing tenant_id: %q", tenantID))
	}
	// Past the budget, the earlier claims ended without an outcome: the
	// dispatcher died mid-delivery (a crash or an out-of-memory kill on this
	// event). Dispatching it again would repeat that, so it is dead-lettered
	// without running a subscriber.
	if row.attempts > maxPoisonAttempts {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.poison.claims_expired",
			slog.String("outbox_id", id),
			slog.String("event_type", eventType),
			slog.Int("poison_attempt_count", row.attempts),
		)
		return o.deadLetterClaimed(ctx, pool, row, fmt.Errorf("delivery did not finish in %d attempts", row.attempts-1))
	}

	dispatchStart := time.Now()
	dispatchCtx := logging.WithAuditScope(ctx, tenantID, companyID, "")
	logging.InfraEvent(
		dispatchCtx, slog.LevelDebug, "outbox.dispatch.started",
		slog.String("outbox_id", id),
		slog.String("event_type", eventType),
		slog.String("tenant_id", tenantID),
		slog.String("company_id", companyID),
	)

	var payload map[string]any
	if len(payloadJSON) > 0 {
		if unmarshalErr := json.Unmarshal(payloadJSON, &payload); unmarshalErr != nil {
			poisonCount := row.attempts
			if poisonCount >= maxPoisonAttempts {
				logging.InfraEvent(
					ctx, slog.LevelError, "outbox.poison.dead_lettered",
					slog.String("outbox_id", id),
					slog.String("event_type", eventType),
					slog.Int("poison_attempt_count", poisonCount),
					logging.ErrorAttr(unmarshalErr),
					slog.String(logging.FieldFailureStep, "json_unmarshal_payload"),
				)
				return o.deadLetterClaimed(ctx, pool, row, unmarshalErr)
			}
			logging.InfraEvent(
				ctx, slog.LevelWarn, "outbox.payload.decode_failed",
				slog.String("outbox_id", id),
				slog.String("event_type", eventType),
				slog.Int("poison_attempt_count", poisonCount),
				logging.ErrorAttr(unmarshalErr),
				slog.String(logging.FieldFailureStep, "json_unmarshal_payload"),
				slog.Bool(logging.FieldRetryable, true),
			)
			o.releaseForRetry(ctx, row)
			return false, nil
		}
	}
	if payload == nil {
		payload = make(map[string]any)
	}

	// No transaction is held while subscribers run: a slow subscriber must
	// not pin a pooled connection.
	succeeded, publishErr := o.publishOutboxEvent(ctx, bus, row, payload)
	if publishErr != nil {
		// A failed publish covers transient conditions (a subscriber timeout or
		// an unavailable concurrency slot) as well as deterministic failures:
		// retry with backoff until the attempt budget is used up, then
		// dead-letter. Subscribers that already succeeded are skipped.
		if row.attempts >= maxPoisonAttempts {
			return o.deadLetterClaimed(ctx, pool, row, publishErr)
		}
		logging.InfraEvent(
			dispatchCtx, slog.LevelWarn, "outbox.dispatch.delivery_failed",
			slog.String("outbox_id", id),
			slog.String("event_type", eventType),
			slog.Int("poison_attempt_count", row.attempts),
			logging.ErrorAttr(publishErr),
			slog.Bool(logging.FieldRetryable, true),
		)
		o.releaseForRetry(ctx, row)
		return false, nil
	}
	markCtx, cancelMark := bookkeepingContext(ctx)
	tag, err := pool.Exec(markCtx, markClaimDeliveredSQL, id, row.claimedUntil)
	cancelMark()
	if err != nil {
		// Every subscriber ran; remember them so the retry of this row does
		// not run them again.
		o.recordDeliveredSubscribers(ctx, id, row.tenantID, succeeded)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.mark_delivered.failed",
			slog.String("outbox_id", id),
			slog.String("event_type", eventType),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureStep, "update_delivered_at"),
			slog.Bool(logging.FieldRetryable, true),
		)
		return false, err
	}
	if tag.RowsAffected() == 0 {
		// The lease ran out and another poller holds the row now: remember
		// the subscribers that ran, so its dispatch skips them.
		o.recordDeliveredSubscribers(ctx, id, row.tenantID, succeeded)
		return false, nil
	}
	recordDelivered()
	elapsed := time.Since(dispatchStart)
	logging.InfraEvent(
		dispatchCtx, slog.LevelDebug, "outbox.dispatch.completed",
		slog.String("outbox_id", id),
		slog.String("event_type", eventType),
		slog.Int64("duration_ms", elapsed.Milliseconds()),
		slog.String("outcome", "delivered"),
	)
	return true, nil
}

// loadPendingRows claims up to limit deliverable rows: it stamps a lease
// (claimed_until) and bumps attempts on rows that are undelivered and not
// currently claimed, so once the claiming transaction commits no other poller
// (another replica, or an overlapping deploy) dispatches the same row.
//
// The pick is a materialized CTE so it runs once. As a joined subquery the
// planner may rescan it for every outer row (it does under row-level
// security), and each rescan locks and returns another row: more rows than
// limit were leased, and the caller dispatches only the ones it asked for.
func (o *PostgresOutbox) loadPendingRows(ctx context.Context, tx pgx.Tx, limit int) ([]pendingOutboxRow, error) {
	rows, err := tx.Query(ctx, `WITH picked AS MATERIALIZED (
			SELECT id FROM `+outboxTable+`
			WHERE delivered_at IS NULL
			  AND (claimed_until IS NULL OR claimed_until <= NOW())
			ORDER BY created_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE `+outboxTable+` o
		SET claimed_until = NOW() + make_interval(secs => $2), attempts = o.attempts + 1
		FROM picked
		WHERE o.id = picked.id
		RETURNING o.id, o.event_type, o.tenant_id, o.company_id, o.entity_id, COALESCE(o.dedup_key, o.id::text), o.payload_json, o.schema_version, o.created_at, o.attempts, o.claimed_until`,
		limit, outboxClaimLease.Seconds())
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.load_pending.query_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "outbox.loadPendingRows"),
			slog.String(logging.FieldFailureStep, "query"),
			slog.Int("limit", limit),
		)
		return nil, err
	}
	defer rows.Close()

	batch := make([]pendingOutboxRow, 0, limit)
	for rows.Next() {
		var row pendingOutboxRow
		if err := rows.Scan(&row.id, &row.eventType, &row.tenantID, &row.companyID, &row.entityID, &row.dedupKey, &row.payloadJSON, &row.schemaVersion, &row.createdAt, &row.attempts, &row.claimedUntil); err != nil {
			logging.LogInfraFailure(ctx, "outbox.load_pending.scan_failed", "outbox.loadPendingRows", "scan", err)
			return nil, err
		}
		batch = append(batch, row)
	}
	if err := rows.Err(); err != nil {
		logging.LogInfraFailure(ctx, "outbox.load_pending.rows_err", "outbox.loadPendingRows", "rows_err", err)
		return nil, err
	}
	// UPDATE ... RETURNING does not preserve the subquery order.
	sort.SliceStable(batch, func(i, j int) bool { return batch[i].createdAt.Before(batch[j].createdAt) })
	return batch, nil
}

func (o *PostgresOutbox) deadLetterClaimed(
	ctx context.Context,
	pool db.Pool,
	row pendingOutboxRow,
	reason error,
) (bool, error) {
	ctx, cancel := bookkeepingContext(ctx)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx) //nolint:errcheck
		}
	}()
	if !o.moveToDead(ctx, tx, row, reason) {
		return false, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}
