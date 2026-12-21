package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// enqueueBatchSize bounds one multi-row insert.
const enqueueBatchSize = 500

type outboxRow struct {
	id          string
	event       events.Event
	payloadJSON []byte
}

// newOutboxRow normalizes event and encodes its payload as the outbox stores it.
func newOutboxRow(ctx context.Context, event events.Event) (outboxRow, error) {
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
		return outboxRow{}, fmt.Errorf("outbox enqueue requires tenant_id")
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
		return outboxRow{}, err
	}
	return outboxRow{id: uuid.New().String(), event: event, payloadJSON: payloadJSON}, nil
}

// EnqueueBatch inserts events as Enqueue does, enqueueBatchSize to a statement:
// a dedup key already stored, or repeated in the batch, is skipped. The
// statements commit separately outside a transaction, so an error may leave the
// earlier ones stored.
func (o *PostgresOutbox) EnqueueBatch(ctx context.Context, batch []events.Event) error {
	for start := 0; start < len(batch); start += enqueueBatchSize {
		if err := o.enqueueRows(ctx, batch[start:min(start+enqueueBatchSize, len(batch))]); err != nil {
			return err
		}
	}
	return nil
}

func (o *PostgresOutbox) enqueueRows(ctx context.Context, batch []events.Event) error {
	n := len(batch)
	ids, types := make([]string, 0, n), make([]string, 0, n)
	tenants, companies := make([]string, 0, n), make([]string, 0, n)
	entities, payloads := make([]string, 0, n), make([]string, 0, n)
	versions := make([]int32, 0, n)
	dedupKeys := make([]*string, 0, n)
	created := make([]time.Time, 0, n)
	for _, event := range batch {
		row, err := newOutboxRow(ctx, event)
		if err != nil {
			return err
		}
		ids = append(ids, row.id)
		types = append(types, string(row.event.Type))
		tenants = append(tenants, row.event.TenantID)
		companies = append(companies, row.event.CompanyID)
		entities = append(entities, row.event.EntityID)
		payloads = append(payloads, string(row.payloadJSON))
		versions = append(versions, int32(row.event.Version))
		var dedupKey *string
		if strings.TrimSpace(row.event.DedupKey) != "" {
			dedupKey = &row.event.DedupKey
		}
		dedupKeys = append(dedupKeys, dedupKey)
		created = append(created, row.event.Timestamp)
	}
	tag, err := typedrepo.Querier(ctx, o.db).Exec(ctx, `
		INSERT INTO `+outboxTable+` (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, dedup_key, created_at)
		SELECT e.id, e.event_type, e.tenant_id, e.company_id, e.entity_id, e.payload_json::jsonb, e.schema_version,
			e.dedup_key, e.created_at
		FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::text[], $5::text[], $6::text[], $7::int[], $8::text[], $9::timestamptz[])
			AS e(id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, dedup_key, created_at)
		ON CONFLICT (tenant_id, dedup_key) WHERE dedup_key IS NOT NULL DO NOTHING`,
		ids, types, tenants, companies, entities, payloads, versions, dedupKeys, created,
	)
	if err != nil {
		return annotateOutboxErr(err)
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "outbox.batch.enqueued",
		slog.Int("events", n),
		slog.Int64("stored", tag.RowsAffected()),
	)
	o.signalWritten()
	return nil
}
