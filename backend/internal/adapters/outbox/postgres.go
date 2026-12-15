package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// Use schema-qualified names: some hosts (poolers, custom roles) leave search_path without public.
	outboxTable     = "event_outbox"
	outboxDeadTable = "event_outbox_dead"
	// outboxDeliveriesTable records which named subscribers handled a row.
	outboxDeliveriesTable = "event_outbox_deliveries"
	// Matches migration 000036 backfill for tenant-scoped events without a company (e.g. auth login).
	outboxUnknownCompanyID = "unknown_company"
	// event_outbox.tenant_id is a UUID column, so the sentinel must also be a UUID.
	outboxUnknownTenantID = "00000000-0000-0000-0000-000000000000"
	// maxPoisonAttempts is how many delivery attempts (decode failures, failed
	// or timed-out subscribers, expired claims) a row gets before it is written
	// to the dead-letter table (if it exists) and skipped. Counted on the row
	// (event_outbox.attempts), so restarts and replicas share one budget.
	maxPoisonAttempts = 5
	// outboxClaimLease is how long a claimed row is hidden from other pollers
	// while it is dispatched outside the claiming transaction. A poller that
	// dies mid-dispatch releases the row when the lease expires.
	outboxClaimLease = 5 * time.Minute
	// outboxRetryBaseDelay/outboxRetryMaxDelay bound the exponential backoff
	// before a failed row is claimed again.
	outboxRetryBaseDelay = 5 * time.Second
	outboxRetryMaxDelay  = 5 * time.Minute
	// outboxBookkeepingTimeout bounds a write that records the outcome of a
	// dispatch (see bookkeepingContext).
	outboxBookkeepingTimeout = 5 * time.Second
	// defaultRetention is how long a delivered outbox row is kept before being purged.
	// Delivered rows are only useful for short-term debugging/audit; without a purge
	// the table grows unbounded and degrades the FOR UPDATE SKIP LOCKED scan.
	defaultRetention = 7 * 24 * time.Hour
	// purgeEvery is how often RunPoller runs PurgeDelivered (every Nth successful poll).
	purgeEvery = 240
	// metricsEvery is how often RunPoller emits backlog/dead-letter gauges (every Nth
	// successful poll). Gated to avoid running the COUNT(*) backlog query on every poll.
	metricsEvery = 12
	// backlogBackpressureThreshold pauses polling when undelivered rows exceed this count.
	backlogBackpressureThreshold = 5000
)

type pendingOutboxRow struct {
	id, eventType, tenantID, companyID, entityID string
	// dedupKey is the producer's dedup key, or the row id when it set none:
	// stable across redeliveries, so subscribers can dedupe on it.
	dedupKey      string
	payloadJSON   []byte
	schemaVersion int
	createdAt     time.Time
	claimedUntil  time.Time
	// attempts counts claims of this row, including the current one.
	attempts int
}

// PostgresOutbox implements events.OutboxWriter and drains to a Bus.
type PostgresOutbox struct {
	db db.DBTX

	// retention is how long a delivered outbox row is kept before PurgeDelivered
	// removes it. Defaults to defaultRetention; override via SetRetention.
	retention time.Duration
}

// NewPostgresOutbox creates an outbox that uses the pool (and tx from context when inside WithTx).
func NewPostgresOutbox(dbtx db.DBTX) *PostgresOutbox {
	return &PostgresOutbox{
		db:        dbtx,
		retention: defaultRetention,
	}
}

// SetRetention overrides how long delivered outbox rows are kept before purge.
// Values <= 0 are ignored so the built-in default remains in effect.
func (o *PostgresOutbox) SetRetention(d time.Duration) {
	if d > 0 {
		o.retention = d
	}
}

// effectiveRetention returns the configured retention, falling back to the
// default for a zero-value PostgresOutbox.
func (o *PostgresOutbox) effectiveRetention() time.Duration {
	if o.retention > 0 {
		return o.retention
	}
	return defaultRetention
}

// Enqueue inserts an event into the outbox in the current transaction (or new connection).
// When called inside TxManager.WithTx, the insert is part of the same transaction.
// The W3C traceparent from the current OTel span is injected into the event TraceID
// so downstream consumers can continue the same distributed trace (GAP-123).
func (o *PostgresOutbox) Enqueue(ctx context.Context, event events.Event) error {
	// Propagate distributed trace: inject traceparent from current OTel span if not already set.
	if event.TraceID == "" {
		if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
			sc := span.SpanContext()
			event.TraceID = fmt.Sprintf("00-%s-%s-%s",
				sc.TraceID().String(),
				sc.SpanID().String(),
				sc.TraceFlags().String(),
			)
		}
	}

	event.TenantID = normalizeOutboxTenantID(event.TenantID)
	if !isValidTenantContextValue(event.TenantID) {
		return fmt.Errorf("outbox enqueue requires tenant_id")
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	event.NormalizeEnvelope()
	event.CompanyID = normalizeOutboxCompanyID(event.CompanyID)
	payloadJSON, err := json.Marshal(persistedPayload(ctx, event))
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "outbox.enqueue.marshal_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "outbox.Enqueue"),
			slog.String(logging.FieldFailureStep, "marshal_payload"),
			slog.String("event_type", string(event.Type)),
		)
		return err
	}
	outboxID := uuid.New().String()
	q := typedrepo.Querier(ctx, o.db)
	// ON CONFLICT matches the partial unique index event_outbox_dedup_tenant_uidx
	// (tenant_id, dedup_key WHERE dedup_key IS NOT NULL, migration 000288). Without it, a
	// caller that re-enqueues the same DedupKey would hit a 23505 that aborts the
	// surrounding business transaction (Enqueue shares the caller's tx); DO NOTHING
	// makes opt-in idempotency a silent no-op as intended. Events with a NULL
	// dedup_key are unaffected (the partial index does not cover them).
	sql := `INSERT INTO ` + outboxTable + ` (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, dedup_key, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (tenant_id, dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING`
	_, err = q.Exec(
		ctx, sql,
		outboxID,
		string(event.Type),
		event.TenantID,
		event.CompanyID,
		event.EntityID,
		payloadJSON,
		event.Version,
		outboxDedupKeyParam(event.DedupKey),
		event.Timestamp,
	)
	if err != nil {
		return annotateOutboxErr(err)
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "outbox.event.enqueued",
		slog.String("outbox_id", outboxID),
		slog.String("event_type", string(event.Type)),
		slog.String("tenant_id", event.TenantID),
		slog.String("company_id", event.CompanyID),
	)
	return nil
}

func (o *PostgresOutbox) transactionalPool(ctx context.Context, operation string) (db.Pool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pool, ok := o.db.(db.Pool)
	if !ok {
		return nil, fmt.Errorf("outbox %s requires a db.Pool for transaction support", operation)
	}
	return pool, nil
}
