package changenotify

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// The app never hands out a plain pool. A listener that only knew that one
// never started, and the other servers ran old rules until their caches ran out.
func TestPostgresListenNotifyRoundTrip(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live Postgres LISTEN/NOTIFY round-trip test")
	}
	for name, wrapped := range map[string]func(*pgxpool.Pool) db.Pool{
		"a plain pool": func(pool *pgxpool.Pool) db.Pool { return pool },
		"the pool of a request": func(pool *pgxpool.Pool) db.Pool {
			return db.NewRLSPool(&db.PoolWithCircuitBreaker{Pool: pool})
		},
		"a pool with a copy to read from": func(pool *pgxpool.Pool) db.Pool {
			return db.NewReadWritePool(db.NewRLSPool(&db.PoolWithCircuitBreaker{Pool: pool}), nil)
		},
	} {
		t.Run(name, func(t *testing.T) { roundTrip(t, dsn, wrapped) })
	}
}

func roundTrip(t *testing.T, dsn string, wrapped func(*pgxpool.Pool) db.Pool) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// One connection: a listener that kept it would leave none for a request.
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()
	// The listener stops before the pool closes, so WaitForNotification ends at once.
	listenerCtx, stopListener := context.WithCancel(ctx)
	defer stopListener()

	listening, received := make(chan struct{}, 1), make(chan Event, 4)
	defer Subscribe(func(ev Event) {
		switch {
		case ev.TenantID == "" && ev.Kind == KindModule:
			listening <- struct{}{}
		case ev.ID == "rt-test-rule":
			received <- ev
		}
	})()

	StartListener(listenerCtx, wrapped(pool))
	select {
	case <-listening:
	case <-time.After(10 * time.Second):
		t.Fatal("nobody listens")
	}

	// Simulate a remote replica publishing a notification with a distinct origin.
	payload, err := json.Marshal(Event{
		Kind:      KindLogic,
		TenantID:  "tenant-rt",
		CompanyID: "company-rt",
		ID:        "rt-test-rule",
		Timestamp: time.Now().UTC().UnixMilli(),
		Origin:    "remote-replica-origin",
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	if _, err := pool.Exec(ctx, `SELECT pg_notify($1, $2)`, Channel, string(payload)); err != nil {
		t.Fatalf("pg_notify failed: %v", err)
	}

	select {
	case ev := <-received:
		if ev.Kind != KindLogic || ev.TenantID != "tenant-rt" || ev.CompanyID != "company-rt" || ev.Origin != "remote-replica-origin" {
			t.Fatalf("unexpected remote event received: %+v", ev)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for Postgres LISTEN/NOTIFY event")
	}
}
