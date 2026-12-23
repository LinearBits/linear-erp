package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DeadLetterRow is a poison event escalated to event_outbox_dead.
type DeadLetterRow struct {
	ID            string
	SourceID      string
	EventType     string
	TenantID      string
	PayloadJSON   []byte
	FailedAt      time.Time
	FailureReason string
}

// NewestOpenDeadLetters returns the newest events nobody has replayed or
// discarded, without their payload.
func (o *PostgresOutbox) NewestOpenDeadLetters(ctx context.Context, limit int) ([]DeadLetterRow, error) {
	rows, err := typedrepo.Querier(ctx, o.db).Query(tenant.BypassContext(ctx), `
		SELECT id::text, event_type, tenant_id::text, failed_at FROM `+outboxDeadTable+`
		WHERE acknowledged_at IS NULL ORDER BY failed_at DESC, id LIMIT $1`, limit)
	if err != nil {
		return nil, annotateOutboxErr(err)
	}
	defer rows.Close()
	var out []DeadLetterRow
	for rows.Next() {
		var row DeadLetterRow
		if err := rows.Scan(&row.ID, &row.EventType, &row.TenantID, &row.FailedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListDeadLetters returns rows from event_outbox_dead. When unackedOnly is true,
// only rows with NULL acknowledged_at are returned.
func (o *PostgresOutbox) ListDeadLetters(ctx context.Context, limit int, unackedOnly bool) ([]DeadLetterRow, error) {
	if limit <= 0 {
		limit = 50
	}
	ctx = tenant.BypassContext(ctx)
	q := typedrepo.Querier(ctx, o.db)
	sql := `SELECT id, source_id, event_type, tenant_id, payload_json, failed_at, COALESCE(failure_reason, '')
		FROM ` + outboxDeadTable
	if unackedOnly {
		sql += ` WHERE acknowledged_at IS NULL`
	}
	sql += ` ORDER BY failed_at ASC LIMIT $1`

	rows, err := q.Query(ctx, sql, limit)
	if err != nil {
		return nil, annotateOutboxErr(err)
	}
	defer rows.Close()

	var out []DeadLetterRow
	for rows.Next() {
		var row DeadLetterRow
		if scanErr := rows.Scan(
			&row.ID, &row.SourceID, &row.EventType, &row.TenantID,
			&row.PayloadJSON, &row.FailedAt, &row.FailureReason,
		); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, annotateOutboxErr(err)
	}
	return out, nil
}

// ReplayDeadLetter puts a dead-letter event back in event_outbox and marks the
// dead-letter row acknowledged so operators can drain the DLQ safely. While
// the original outbox row still exists (delivered rows are kept for the
// retention window) it is the one reopened: the replay keeps the event's id
// and dedup key, so subscribers and webhook receivers see a redelivery, not a
// second event, and the subscribers that already handled it are skipped. Once
// the original is purged the event is enqueued again under the same id and key.
func (o *PostgresOutbox) ReplayDeadLetter(ctx context.Context, deadID string) error {
	deadID = strings.TrimSpace(deadID)
	if deadID == "" {
		return fmt.Errorf("dead-letter id is required")
	}

	pool, ok := o.db.(db.Pool)
	if !ok {
		return fmt.Errorf("outbox ReplayDeadLetter requires a db.Pool for transaction support")
	}

	ctx = tenant.BypassContext(ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.dead_letter.begin_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "outbox.ReplayDeadLetter"),
			slog.String(logging.FieldFailureStep, "begin"),
			slog.String("dead_letter_id", deadID),
		)
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx) //nolint:errcheck
		}
	}()

	var (
		eventType, tenantID, companyID, entityID string
		sourceID, dedupKey                       string
		schemaVersion                            int
		payloadJSON                              []byte
		delivered                                []string
	)
	err = tx.QueryRow(ctx, `SELECT event_type, tenant_id, COALESCE(company_id, ''), COALESCE(entity_id, ''),
			schema_version, payload_json, delivered_subscribers, source_id::text, COALESCE(dedup_key, '')
		FROM `+outboxDeadTable+`
		WHERE id = $1 AND acknowledged_at IS NULL
		FOR UPDATE`, deadID).Scan(&eventType, &tenantID, &companyID, &entityID, &schemaVersion, &payloadJSON, &delivered, &sourceID, &dedupKey)
	if err != nil {
		if isNoRows(err) {
			return fmt.Errorf("dead-letter %s not found or already acknowledged", deadID)
		}
		return annotateOutboxErr(err)
	}

	reopened, err := tx.Exec(ctx, `UPDATE `+outboxTable+`
		SET delivered_at = NULL, attempts = 0, claimed_until = NULL
		WHERE id = $1 AND delivered_at IS NOT NULL`, sourceID)
	if err != nil {
		return annotateOutboxErr(err)
	}
	if reopened.RowsAffected() == 0 {
		if err := o.enqueueReplayCopy(ctx, tx, sourceID, dedupKey, eventType, tenantID, companyID, entityID, schemaVersion, payloadJSON, delivered); err != nil {
			return err
		}
	}

	tag, err := tx.Exec(ctx, `UPDATE `+outboxDeadTable+` SET acknowledged_at = NOW() WHERE id = $1`, deadID)
	if err != nil {
		return annotateOutboxErr(err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("dead-letter %s was not acknowledged", deadID)
	}

	if err := tx.Commit(ctx); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.dead_letter.commit_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "outbox.ReplayDeadLetter"),
			slog.String(logging.FieldFailureStep, "commit"),
			slog.String("dead_letter_id", deadID),
		)
		return err
	}
	committed = true
	return nil
}

// AcknowledgeDeadLetter marks a dead-letter event handled without replaying it
// and reports whether an open entry had that id. The row is kept: the event's
// record stays available to whoever has to explain why it was never delivered.
func (o *PostgresOutbox) AcknowledgeDeadLetter(ctx context.Context, deadID string) (bool, error) {
	deadID = strings.TrimSpace(deadID)
	if deadID == "" {
		return false, fmt.Errorf("dead-letter id is required")
	}
	ctx = tenant.BypassContext(ctx)
	tag, err := typedrepo.Querier(ctx, o.db).Exec(ctx,
		`UPDATE `+outboxDeadTable+` SET acknowledged_at = NOW() WHERE id = $1 AND acknowledged_at IS NULL`, deadID)
	if err != nil {
		return false, annotateOutboxErr(err)
	}
	return tag.RowsAffected() == 1, nil
}

// enqueueReplayCopy enqueues a dead-letter event whose original outbox row was
// purged. The row takes the original's id and dedup key (both are free again
// after the purge), so the replay reaches subscribers and webhook receivers as
// the event they may already know, and carries over the subscribers that
// handled it. An original that still exists undelivered is already on its way:
// nothing is added beside it.
func (o *PostgresOutbox) enqueueReplayCopy(
	ctx context.Context, tx pgx.Tx,
	sourceID, dedupKey, eventType, tenantID, companyID, entityID string,
	schemaVersion int, payloadJSON []byte, delivered []string,
) error {
	if entityID == "" {
		entityID = extractEntityIDFromPayloadWithContext(ctx, payloadJSON)
	}
	// A row whose producer set no key is keyed by its id (see loadPendingRows).
	var key any
	if dedupKey != "" && dedupKey != sourceID {
		key = dedupKey
	}
	inserted, err := tx.Exec(ctx, `INSERT INTO `+outboxTable+` (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, dedup_key, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (id) DO NOTHING`,
		sourceID,
		eventType,
		normalizeOutboxTenantID(tenantID),
		normalizeOutboxCompanyID(companyID),
		entityID,
		payloadJSON,
		schemaVersion,
		key,
	)
	if err != nil {
		return annotateOutboxErr(err)
	}
	if inserted.RowsAffected() == 0 {
		return nil
	}
	// Subscribers that handled the event before it was dead-lettered must not
	// run again: carry their delivery records over to the replayed row.
	if len(delivered) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO `+outboxDeliveriesTable+` (outbox_id, subscriber, tenant_id)
			SELECT $1, name, $3 FROM unnest($2::text[]) AS name
			ON CONFLICT DO NOTHING`,
			sourceID, delivered, normalizeOutboxTenantID(tenantID)); err != nil {
			return annotateOutboxErr(err)
		}
	}
	return nil
}

func extractEntityIDFromPayload(payloadJSON []byte) string {
	return extractEntityIDFromPayloadWithContext(logging.RootContext("outbox", "dead_letter"), payloadJSON)
}

func extractEntityIDFromPayloadWithContext(ctx context.Context, payloadJSON []byte) string {
	if len(payloadJSON) == 0 {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.dead_letter.payload_parse_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "outbox.extractEntityIDFromPayload"),
			slog.String(logging.FieldFailureStep, "unmarshal"),
		)
		return ""
	}
	for _, key := range []string{"entity_id", "entityId", "id"} {
		if v, ok := payload[key]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}
