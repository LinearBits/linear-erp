package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestEnqueue_DefaultsAndIdempotencyArgs(t *testing.T) {
	t.Parallel()

	db := &execCaptureDB{}
	err := NewPostgresOutbox(db).Enqueue(context.Background(), events.Event{
		Type:     events.ProductCreated,
		TenantID: "tenant-1",
		EntityID: "product-1",
		Payload:  map[string]any{"name": "tea"},
		DedupKey: "product-1:create",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if !strings.Contains(db.sql, "ON CONFLICT (tenant_id, dedup_key)") {
		t.Fatalf("expected idempotent insert, got %q", db.sql)
	}
	if len(db.args) != 9 {
		t.Fatalf("arg count=%d want 9", len(db.args))
	}
	if id, ok := db.args[0].(string); !ok || strings.TrimSpace(id) == "" {
		t.Fatalf("outbox id=%v, want generated string", db.args[0])
	}
	if db.args[1] != string(events.ProductCreated) || db.args[2] != "tenant-1" ||
		db.args[3] != outboxUnknownCompanyID || db.args[4] != "product-1" ||
		db.args[6] != 1 || db.args[7] != "product-1:create" {
		t.Fatalf("unexpected enqueue args: %#v", db.args)
	}
	payload, ok := db.args[5].([]byte)
	if !ok {
		t.Fatalf("payload arg type=%T want []byte", db.args[5])
	}
	var decoded map[string]string
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("payload JSON: %v", err)
	}
	if decoded["name"] != "tea" {
		t.Fatalf("payload=%v", decoded)
	}
	if ts, ok := db.args[8].(time.Time); !ok || ts.IsZero() {
		t.Fatalf("timestamp arg=%v, want non-zero time", db.args[8])
	}
}

func TestEnqueue_RejectsUnmarshalablePayloadBeforeWrite(t *testing.T) {
	t.Parallel()

	db := &execCaptureDB{}
	err := NewPostgresOutbox(db).Enqueue(context.Background(), events.Event{
		Type:     events.ProductCreated,
		TenantID: "tenant-1",
		Payload:  map[string]any{"bad": func() {}},
	})
	if err == nil {
		t.Fatal("expected payload marshal error")
	}
	if db.called {
		t.Fatal("did not expect DB write after marshal failure")
	}
}

func TestRetentionPurgeAndStatusQueries(t *testing.T) {
	t.Parallel()

	purgeDB := &execCaptureDB{tag: pgconn.NewCommandTag("DELETE 7")}
	purged, err := NewPostgresOutbox(purgeDB).PurgeDelivered(context.Background(), time.Unix(100, 0))
	if err != nil {
		t.Fatalf("PurgeDelivered: %v", err)
	}
	if purged != 7 {
		t.Fatalf("purged=%d want 7", purged)
	}
	if !strings.Contains(purgeDB.sql, "delivered_at IS NOT NULL") {
		t.Fatalf("unexpected purge SQL: %q", purgeDB.sql)
	}

	statusDB := &scalarRowDB{values: []any{int64(3)}}
	count, err := NewPostgresOutbox(statusDB).DeadLetterStatus(context.Background())
	if err != nil {
		t.Fatalf("DeadLetterStatus: %v", err)
	}
	if count != 3 {
		t.Fatalf("dead-letter count=%d want 3", count)
	}
}

func TestDeadLetterStatus_PropagatesQueryErrors(t *testing.T) {
	t.Parallel()

	missingTable := &pgconn.PgError{Code: "42P01", Message: "undefined table"}
	if _, err := NewPostgresOutbox(&scalarRowDB{err: missingTable}).DeadLetterStatus(context.Background()); err == nil {
		t.Fatal("a missing dead-letter table is a broken deployment, not an empty queue")
	}
}

func TestOutboxMetricsAndRetentionConfig(t *testing.T) {
	o := NewPostgresOutbox(nil)
	o.SetRetention(-time.Hour)
	if got := o.effectiveRetention(); got != defaultRetention {
		t.Fatalf("retention=%v want default %v", got, defaultRetention)
	}
	o.SetRetention(2 * time.Hour)
	if got := o.effectiveRetention(); got != 2*time.Hour {
		t.Fatalf("retention=%v want 2h", got)
	}

	cfg := DefaultPollerConfig(250*time.Millisecond, 25)
	if cfg.Interval != 250*time.Millisecond || cfg.BatchSize != 25 ||
		cfg.MaxBackoffMultiple != defaultPollerMaxBackoffMultiple ||
		cfg.PurgeEvery != purgeEvery || cfg.MetricsEvery != metricsEvery ||
		cfg.BacklogThreshold != backlogBackpressureThreshold || cfg.DeliveredRetention != defaultRetention {
		t.Fatalf("unexpected default poller config: %+v", cfg)
	}

	beforeDelivered := counterValue(t, outboxDeliveredTotal)
	recordDelivered()
	if after := counterValue(t, outboxDeliveredTotal); after-beforeDelivered != 1 {
		t.Fatalf("delivered counter delta=%v want 1", after-beforeDelivered)
	}

	recordDeadLettered("")
	setBacklogGauges(11, 22.5)
	setDeadLetterSize(4)
	if got := gaugeValue(t, outboxBacklogSize); got != 11 {
		t.Fatalf("backlog gauge=%v want 11", got)
	}
	if got := gaugeValue(t, outboxBacklogOldestSeconds); got != 22.5 {
		t.Fatalf("oldest gauge=%v want 22.5", got)
	}
	if got := gaugeValue(t, outboxDeadLetterSize); got != 4 {
		t.Fatalf("dead-letter gauge=%v want 4", got)
	}
}

type execCaptureDB struct {
	stubDBTX
	sql    string
	args   []any
	tag    pgconn.CommandTag
	called bool
	err    error
}

func (db *execCaptureDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	db.called = true
	db.sql = sql
	db.args = args
	if db.err != nil {
		return pgconn.CommandTag{}, db.err
	}
	if db.tag.String() != "" {
		return db.tag, nil
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

type scalarRowDB struct {
	stubDBTX
	values []any
	err    error
}

func (db *scalarRowDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return scalarRow{values: db.values, err: db.err}
}

type scalarRow struct {
	values []any
	err    error
}

func (r scalarRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(r.values) < len(dest) {
		return errors.New("not enough scalar row values")
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *int64:
			*d = r.values[i].(int64)
		case *float64:
			*d = r.values[i].(float64)
		default:
			return errors.New("unsupported scalar destination")
		}
	}
	return nil
}

func gaugeValue(t *testing.T, g interface{ Write(*dto.Metric) error }) float64 {
	t.Helper()
	var m dto.Metric
	if err := g.Write(&m); err != nil {
		t.Fatalf("failed to read gauge: %v", err)
	}
	return m.GetGauge().GetValue()
}
