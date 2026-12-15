//go:build integration

package outbox

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOutboxPreviousClaimCannotChangeNewLease_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	eventType := events.Type("test.outbox.previous_claim." + uuid.NewString())
	o := NewPostgresOutbox(pool)
	if err := o.Enqueue(ctx, events.Event{
		Type: eventType, TenantID: uuid.NewString(), CompanyID: "company-lease",
		Timestamp: time.Now().Add(-time.Hour), Payload: map[string]any{"fixture": true},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM `+outboxDeadTable+` WHERE event_type = $1`, eventType)
		_, _ = pool.Exec(context.Background(), `DELETE FROM `+outboxTable+` WHERE event_type = $1`, eventType)
	})

	claim := func() pendingOutboxRow {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		rows, err := o.loadPendingRows(ctx, tx, 1)
		if err != nil || len(rows) != 1 || rows[0].eventType != string(eventType) {
			t.Fatalf("expected to claim the fixture, got %v, err %v", rows, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return rows[0]
	}

	oldClaim := claim()
	if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NOW() - interval '1 second' WHERE id = $1`, oldClaim.id); err != nil {
		t.Fatal(err)
	}
	newClaim := claim()

	bus := events.NewBus()
	bus.Subscribe(eventType, "test", func(context.Context, events.Event) error { return nil })
	if done, err := o.finishClaimedDelivery(ctx, pool, bus, oldClaim); err != nil || done {
		t.Fatalf("previous claim marked delivery complete: %v, err %v", done, err)
	}
	o.releaseForRetry(ctx, oldClaim)
	if done, err := o.deadLetterClaimed(ctx, pool, oldClaim, errors.New("fixture failed")); err != nil || done {
		t.Fatalf("previous claim marked delivery dead: %v, err %v", done, err)
	}
	var until time.Time
	var delivered bool
	if err := pool.QueryRow(ctx, `SELECT claimed_until, delivered_at IS NOT NULL FROM `+outboxTable+` WHERE id = $1`, oldClaim.id).
		Scan(&until, &delivered); err != nil {
		t.Fatal(err)
	}
	if delivered || !until.Equal(newClaim.claimedUntil) {
		t.Fatalf("new lease changed, delivered=%v, lease=%s, want %s", delivered, until, newClaim.claimedUntil)
	}
	if done, err := o.finishClaimedDelivery(ctx, pool, bus, newClaim); err != nil || !done {
		t.Fatalf("current claim failed to mark delivery complete: %v, err %v", done, err)
	}
}

func TestOutboxDrainContinuesPastRescheduledDelivery_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	eventType := events.Type("test.outbox.drain." + uuid.NewString())
	tenantID := uuid.NewString()
	o := NewPostgresOutbox(pool)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM `+outboxTable+` WHERE event_type = $1`, eventType)
	})
	for i, entityID := range []string{"fails", "ready-1", "ready-2"} {
		if err := o.Enqueue(ctx, events.Event{
			Type: eventType, TenantID: tenantID, CompanyID: "company-drain", EntityID: entityID,
			Timestamp: time.Now().Add(time.Duration(i-3) * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	bus := events.NewBus()
	var delivered []string
	bus.Subscribe(eventType, "test", func(_ context.Context, event events.Event) error {
		if event.EntityID == "fails" {
			return errors.New("fixture failed")
		}
		delivered = append(delivered, event.EntityID)
		return nil
	})
	total, err := o.drainAvailableBatches(ctx, bus, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(delivered, []string{"ready-1", "ready-2"}) {
		t.Fatalf("drain delivered these fixture events: %v, want both ready events", delivered)
	}
	if total < len(delivered) {
		t.Fatalf("reported %d deliveries, want at least the %d fixture events", total, len(delivered))
	}
}

func TestOutboxClaimLeaseAndDurablePartialRetry_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)

	evtType := events.Type("test.outbox.lease." + uuid.NewString())
	tenantID := uuid.NewString()
	if err := NewPostgresOutbox(pool).Enqueue(ctx, events.Event{
		Type: evtType, TenantID: tenantID, CompanyID: "company-lease", EntityID: "e1",
		Payload: map[string]any{"k": "v"}, Timestamp: time.Now(),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	var rowID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM `+outboxTable+` WHERE event_type = $1`, string(evtType)).Scan(&rowID); err != nil {
		t.Fatalf("find row: %v", err)
	}
	expire := func() {
		if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NOW() - interval '1 second' WHERE id = $1`, rowID); err != nil {
			t.Fatal(err)
		}
	}

	var flaky, steady atomic.Int32
	failFlaky := atomic.Bool{}
	failFlaky.Store(true)
	bus := events.NewBus()
	bus.Subscribe(evtType, "flaky", func(context.Context, events.Event) error {
		flaky.Add(1)
		if failFlaky.Load() {
			panic("flaky subscriber")
		}
		return nil
	})
	bus.Subscribe(evtType, "steady", func(context.Context, events.Event) error { steady.Add(1); return nil })

	// Another poller holds a live claim: this poller must not dispatch the row.
	if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NOW() + interval '1 minute' WHERE id = $1`, rowID); err != nil {
		t.Fatal(err)
	}
	o := NewPostgresOutbox(pool)
	if _, err := o.PollAndDeliver(ctx, bus, 1000); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if flaky.Load()+steady.Load() != 0 {
		t.Fatalf("claimed row was dispatched by a second poller")
	}

	// First attempt: flaky fails, steady succeeds; row is backed off, not delivered.
	expire()
	if _, err := o.PollAndDeliver(ctx, bus, 1000); err != nil {
		t.Fatalf("poll: %v", err)
	}
	var attempts int
	var delivered, backedOff bool
	if err := pool.QueryRow(ctx, `SELECT attempts, delivered_at IS NOT NULL, claimed_until > NOW() FROM `+outboxTable+` WHERE id = $1`, rowID).
		Scan(&attempts, &delivered, &backedOff); err != nil {
		t.Fatal(err)
	}
	if delivered || !backedOff || attempts != 1 || flaky.Load() != 1 || steady.Load() != 1 {
		t.Fatalf("after failure: attempts=%d delivered=%v backedOff=%v flaky=%d steady=%d", attempts, delivered, backedOff, flaky.Load(), steady.Load())
	}

	var recorded []string
	rows, err := pool.Query(ctx, `SELECT subscriber FROM `+outboxDeliveriesTable+` WHERE outbox_id = $1`, rowID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		recorded = append(recorded, name)
	}
	rows.Close()
	if len(recorded) != 1 || recorded[0] != "steady" {
		t.Fatalf("recorded deliveries=%v want [steady]", recorded)
	}

	// Retry on another replica (a fresh outbox, no in-process state): only
	// the failed subscriber runs again.
	failFlaky.Store(false)
	expire()
	if _, err := NewPostgresOutbox(pool).PollAndDeliver(ctx, bus, 1000); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT delivered_at IS NOT NULL FROM `+outboxTable+` WHERE id = $1`, rowID).Scan(&delivered); err != nil {
		t.Fatal(err)
	}
	if !delivered || flaky.Load() != 2 || steady.Load() != 1 {
		t.Fatalf("after retry: delivered=%v flaky=%d steady=%d", delivered, flaky.Load(), steady.Load())
	}
}

// A dead-lettered event is replayed as the original (company, entity, dedup
// key) and only to the subscribers that had not handled it.
func TestOutboxDeadLetterReplayKeepsContextAndDeliveries_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)

	evtType := events.Type("test.outbox.dlq." + uuid.NewString())
	tenantID := uuid.NewString()
	o := NewPostgresOutbox(pool)
	if err := o.Enqueue(ctx, events.Event{
		Type: evtType, TenantID: tenantID, CompanyID: "company-dlq", EntityID: "e-dlq",
		Payload: map[string]any{"k": "v"}, Timestamp: time.Now(),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	var broken, steady atomic.Int32
	fail := atomic.Bool{}
	fail.Store(true)
	var seen []events.Event
	bus := events.NewBus()
	bus.Subscribe(evtType, "broken", func(_ context.Context, e events.Event) error {
		broken.Add(1)
		seen = append(seen, e)
		if fail.Load() {
			return errors.New("downstream unavailable")
		}
		return nil
	})
	bus.Subscribe(evtType, "steady", func(context.Context, events.Event) error { steady.Add(1); return nil })

	pollOnce := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NULL WHERE event_type = $1 AND delivered_at IS NULL`, string(evtType)); err != nil {
			t.Fatal(err)
		}
		if _, err := o.PollAndDeliver(ctx, bus, 1000); err != nil {
			t.Fatalf("poll: %v", err)
		}
	}
	for i := 0; i < maxPoisonAttempts; i++ {
		pollOnce()
	}
	if steady.Load() != 1 || broken.Load() != int32(maxPoisonAttempts) {
		t.Fatalf("before dead-letter: steady=%d broken=%d", steady.Load(), broken.Load())
	}
	if len(seen) < 2 || seen[0].DedupKey == "" || seen[0].DedupKey != seen[1].DedupKey {
		t.Fatalf("redeliveries must carry one stable dedup key, got %q / %q", seen[0].DedupKey, seen[1].DedupKey)
	}

	var deadID, companyID, entityID string
	var delivered []string
	if err := pool.QueryRow(ctx, `SELECT id::text, company_id, entity_id, delivered_subscribers FROM `+outboxDeadTable+`
		WHERE event_type = $1 AND acknowledged_at IS NULL`, string(evtType)).Scan(&deadID, &companyID, &entityID, &delivered); err != nil {
		t.Fatalf("dead-letter row: %v", err)
	}
	if companyID != "company-dlq" || entityID != "e-dlq" || len(delivered) != 1 || delivered[0] != "steady" {
		t.Fatalf("dead-letter row company=%q entity=%q delivered=%v", companyID, entityID, delivered)
	}
	if n, err := o.DeadLetterStatus(ctx); err != nil || n < 1 {
		t.Fatalf("DeadLetterStatus=%d err=%v", n, err)
	}

	fail.Store(false)
	if err := o.ReplayDeadLetter(ctx, deadID); err != nil {
		t.Fatalf("replay: %v", err)
	}
	pollOnce()
	if steady.Load() != 1 || broken.Load() != int32(maxPoisonAttempts)+1 {
		t.Fatalf("after replay: steady=%d (must not rerun) broken=%d", steady.Load(), broken.Load())
	}
	last := seen[len(seen)-1]
	if last.CompanyID != "company-dlq" || last.EntityID != "e-dlq" {
		t.Fatalf("replayed event lost its context: company=%q entity=%q", last.CompanyID, last.EntityID)
	}
	if last.DedupKey != seen[0].DedupKey {
		t.Fatalf("a replay must keep the event's dedup key: %q, was %q", last.DedupKey, seen[0].DedupKey)
	}
}

// An event that is dead-lettered, replayed and fails again must be back in the
// dead-letter list. Its row there already exists (one per source event) and
// was acknowledged by the replay: left that way the event was marked
// delivered and visible nowhere.
func TestOutboxReplayedEventThatFailsAgainIsDeadLetteredAgain_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)

	evtType := events.Type("test.outbox.redlq." + uuid.NewString())
	o := NewPostgresOutbox(pool)
	if err := o.Enqueue(ctx, events.Event{
		Type: evtType, TenantID: uuid.NewString(), CompanyID: "company-redlq", EntityID: "e-redlq",
		Payload: map[string]any{"k": "v"}, Timestamp: time.Now(),
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	bus := events.NewBus()
	bus.Subscribe(evtType, "broken", func(context.Context, events.Event) error { return errors.New("still down") })
	exhaust := func() {
		t.Helper()
		for i := 0; i < maxPoisonAttempts; i++ {
			if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NULL WHERE event_type = $1 AND delivered_at IS NULL`, string(evtType)); err != nil {
				t.Fatal(err)
			}
			if _, err := o.PollAndDeliver(ctx, bus, 1000); err != nil {
				t.Fatalf("poll: %v", err)
			}
		}
	}
	openDeadLetters := func() (id string, n int) {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT id::text FROM `+outboxDeadTable+` WHERE event_type = $1 AND acknowledged_at IS NULL`, string(evtType))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			n++
		}
		return id, n
	}

	exhaust()
	deadID, n := openDeadLetters()
	if n != 1 {
		t.Fatalf("after the first failures: %d open dead letters, want 1", n)
	}
	if err := o.ReplayDeadLetter(ctx, deadID); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if _, n := openDeadLetters(); n != 0 {
		t.Fatalf("a replayed dead letter is acknowledged, %d still open", n)
	}
	exhaust()
	if _, n := openDeadLetters(); n != 1 {
		t.Fatalf("the replayed event failed again and is in no list: %d open dead letters, want 1", n)
	}
	var pending int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+outboxTable+` WHERE event_type = $1 AND delivered_at IS NULL`, string(evtType)).Scan(&pending); err != nil || pending != 0 {
		t.Fatalf("pending rows = %d err=%v", pending, err)
	}
}

// Once the original outbox row is purged, a replay re-enqueues the event under
// its own id and dedup key: receivers see the event they know, not a new one.
func TestOutboxReplayAfterPurgeKeepsTheEventKey_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)

	for _, producerKey := range []string{"", "order-77-paid-" + uuid.NewString()} {
		evtType := events.Type("test.outbox.purged." + uuid.NewString())
		o := NewPostgresOutbox(pool)
		if err := o.Enqueue(ctx, events.Event{
			Type: evtType, TenantID: uuid.NewString(), CompanyID: "company-purged", EntityID: "e-purged",
			Payload: map[string]any{"k": "v"}, Timestamp: time.Now(), DedupKey: producerKey,
		}); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
		var keys []string
		fail := atomic.Bool{}
		fail.Store(true)
		bus := events.NewBus()
		bus.Subscribe(evtType, "receiver", func(_ context.Context, e events.Event) error {
			keys = append(keys, e.DedupKey)
			if fail.Load() {
				return errors.New("down")
			}
			return nil
		})
		poll := func() {
			t.Helper()
			if _, err := pool.Exec(ctx, `UPDATE `+outboxTable+` SET claimed_until = NULL WHERE event_type = $1 AND delivered_at IS NULL`, string(evtType)); err != nil {
				t.Fatal(err)
			}
			if _, err := o.PollAndDeliver(ctx, bus, 1000); err != nil {
				t.Fatalf("poll: %v", err)
			}
		}
		for i := 0; i < maxPoisonAttempts; i++ {
			poll()
		}
		// The retention purge removes the delivered original.
		if _, err := pool.Exec(ctx, `DELETE FROM `+outboxTable+` WHERE event_type = $1`, string(evtType)); err != nil {
			t.Fatal(err)
		}
		var deadID string
		if err := pool.QueryRow(ctx, `SELECT id::text FROM `+outboxDeadTable+` WHERE event_type = $1 AND acknowledged_at IS NULL`, string(evtType)).Scan(&deadID); err != nil {
			t.Fatalf("dead-letter row: %v", err)
		}
		fail.Store(false)
		if err := o.ReplayDeadLetter(ctx, deadID); err != nil {
			t.Fatalf("replay: %v", err)
		}
		before := len(keys)
		poll()
		if len(keys) != before+1 {
			t.Fatalf("producer key %q: the replay was not delivered", producerKey)
		}
		if keys[len(keys)-1] != keys[0] || keys[0] == "" {
			t.Fatalf("producer key %q: replay after purge changed the event key: %q, was %q", producerKey, keys[len(keys)-1], keys[0])
		}
		if producerKey != "" && keys[0] != producerKey {
			t.Fatalf("event key %q, want the producer's %q", keys[0], producerKey)
		}
	}
}
