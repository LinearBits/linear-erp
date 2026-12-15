//go:build integration

package outbox

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOutboxEnqueueAndPollAndDeliver_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	outboxInTx := NewPostgresOutbox(tx)
	evt := events.Event{
		Type:      events.ProductCreated,
		TenantID:  tenantID,
		CompanyID: "company-outbox-test",
		EntityID:  "entity-123",
		Payload:   map[string]any{"name": "Test Product"},
		Timestamp: time.Now(),
	}
	if err := outboxInTx.Enqueue(ctx, evt); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("enqueue: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Subscribe to the bus and count deliveries
	var delivered atomic.Int32
	bus := events.NewBus()
	bus.Subscribe(events.ProductCreated, "test", func(_ context.Context, e events.Event) error {
		if e.EntityID == "entity-123" && e.TenantID == tenantID {
			delivered.Store(1)
		}
		return nil
	})

	// Poll and deliver using the pool (same as background poller)
	outboxPoller := NewPostgresOutbox(pool)
	n, err := outboxPoller.PollAndDeliver(ctx, bus, 10)
	if err != nil {
		t.Fatalf("poll and deliver: %v", err)
	}
	if n < 1 {
		t.Errorf("expected at least 1 event delivered, got %d", n)
	}
	if delivered.Load() != 1 {
		t.Error("expected bus handler to be invoked with the enqueued event")
	}
}

// TestOutboxMultiCompanyIsolation_Integration proves that even though the outbox
// poller is global by design (it drains all undelivered rows across every company),
// downstream isolation is preserved: each delivered event carries its originating
// company_id, so a subscriber that segregates by company_id (as BroadcastToTenant and
// company-scoped cache keys do) only acts on events belonging to its own company.
//
// The test enqueues events for two distinct companies, drains them through a single
// global poll, and asserts that per-company subscribers never observe each other's
// events.
func TestOutboxMultiCompanyIsolation_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	const (
		companyA = "company-iso-A"
		companyB = "company-iso-B"
		entityA  = "entity-iso-A"
		entityB  = "entity-iso-B"
	)

	enqueue := func(companyID, entityID string) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		ob := NewPostgresOutbox(tx)
		if err := ob.Enqueue(ctx, events.Event{
			Type:      events.ProductCreated,
			TenantID:  tenantID,
			CompanyID: companyID,
			EntityID:  entityID,
			Payload:   map[string]any{"company_id": companyID},
			Timestamp: time.Now(),
		}); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("enqueue (%s): %v", companyID, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit (%s): %v", companyID, err)
		}
	}

	enqueue(companyA, entityA)
	enqueue(companyB, entityB)

	// Build company-scoped subscribers that mimic BroadcastToTenant / cache-key
	// behaviour: each only reacts to events whose CompanyID matches its own.
	var (
		mu       sync.Mutex
		seenByCo = map[string][]string{} // companyID -> entity IDs the subscriber accepted
		leaked   atomic.Int32
	)
	makeSubscriber := func(ownCompany string) events.Handler {
		return func(_ context.Context, e events.Event) error {
			if e.CompanyID != ownCompany {
				// A correctly-isolated subscriber must drop foreign-company events.
				leaked.Add(1)
				return nil
			}
			mu.Lock()
			seenByCo[ownCompany] = append(seenByCo[ownCompany], e.EntityID)
			mu.Unlock()
			return nil
		}
	}

	bus := events.NewBus()
	bus.Subscribe(events.ProductCreated, "test", makeSubscriber(companyA))
	bus.Subscribe(events.ProductCreated, "test", makeSubscriber(companyB))

	// Single global poll drains rows for BOTH companies (poller is global by design).
	outboxPoller := NewPostgresOutbox(pool)
	if _, err := outboxPoller.PollAndDeliver(ctx, bus, 50); err != nil {
		t.Fatalf("poll and deliver: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if got := seenByCo[companyA]; len(got) != 1 || got[0] != entityA {
		t.Errorf("company A subscriber: expected only [%s], got %v", entityA, got)
	}
	if got := seenByCo[companyB]; len(got) != 1 || got[0] != entityB {
		t.Errorf("company B subscriber: expected only [%s], got %v", entityB, got)
	}
	// leaked counts foreign-company events that subscribers correctly *refused*; it is
	// expected to be >0 (each subscriber sees the other company's event and drops it).
	// The isolation guarantee is that no foreign event was ever *accepted* above.
	if leaked.Load() == 0 {
		t.Log("note: no cross-company delivery observed (companies may have been polled separately)")
	}
}

// TestPollAndDeliver_FailedPublishDoesNotMarkDelivered_Integration verifies that
// when a handler panics, the outbox row stays undelivered.
func TestPollAndDeliver_FailedPublishDoesNotMarkDelivered_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, ctx)

	outboxID := uuid.NewString()
	tenantID := uuid.NewString()
	_, err := pool.Exec(ctx, `
		INSERT INTO event_outbox (id, event_type, tenant_id, company_id, entity_id, payload_json, schema_version, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, 1, NOW())`,
		outboxID, string(events.ProductCreated), tenantID, "company-batch", "entity-batch-fail", `{"name":"fail-test"}`,
	)
	if err != nil {
		t.Fatalf("insert outbox row: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM event_outbox WHERE id = $1`, outboxID)
	})

	bus := events.NewBus()
	bus.Subscribe(events.ProductCreated, "test", func(_ context.Context, _ events.Event) error {
		panic("simulated handler failure")
	})

	outboxPoller := NewPostgresOutbox(pool)
	n, err := outboxPoller.PollAndDeliver(ctx, bus, 10)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if n != 0 {
		t.Fatalf("expected 0 delivered when publish fails, got %d", n)
	}

	var deliveredAt *time.Time
	err = pool.QueryRow(ctx, `SELECT delivered_at FROM event_outbox WHERE id = $1`, outboxID).Scan(&deliveredAt)
	if err != nil {
		t.Fatalf("query delivered_at: %v", err)
	}
	if deliveredAt != nil {
		t.Fatal("expected delivered_at to remain NULL after a failed publish")
	}
}

// Subscribers run as the event's tenant, so row-level security confines them
// to it even though the poller reads every tenant's rows with a bypass.
func TestOutboxSubscribersRunInEventTenantScope_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	if err := NewPostgresOutbox(pool).Enqueue(tenant.BypassContext(ctx), events.Event{
		Type:      events.ProductCreated,
		TenantID:  tenantID,
		CompanyID: "company-scope-test",
		EntityID:  "entity-scope",
		Payload:   map[string]any{},
		Timestamp: time.Now(),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	var seen tenant.Scope
	bus := events.NewBus()
	bus.Subscribe(events.ProductCreated, "scope-test", func(hctx context.Context, e events.Event) error {
		if e.TenantID == tenantID {
			seen = tenant.FromContext(hctx)
		}
		return nil
	})
	for seen.TenantID == "" {
		n, err := NewPostgresOutbox(pool).PollAndDeliver(tenant.BypassContext(ctx), bus, 50)
		if err != nil {
			t.Fatalf("poll and deliver: %v", err)
		}
		if n == 0 {
			break
		}
	}
	if seen.TenantID != tenantID || seen.CompanyID != "company-scope-test" {
		t.Fatalf("subscriber scope = %+v, want the event's tenant and company", seen)
	}
}
