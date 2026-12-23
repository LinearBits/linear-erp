package changenotify

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresListenNotifyRoundTrip(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live Postgres LISTEN/NOTIFY round-trip test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()
	// Cancel listener context BEFORE pool.Close runs (LIFO defers) so WaitForNotification exits immediately.
	listenerCtx, stopListener := context.WithCancel(ctx)
	defer stopListener()

	received := make(chan Event, 4)
	unsub := Subscribe(func(ev Event) {
		if ev.ID == "rt-test-rule" {
			received <- ev
		}
	})
	defer unsub()

	StartListener(listenerCtx, pool)
	// Give the listener goroutine a moment to establish LISTEN before notifying.
	time.Sleep(150 * time.Millisecond)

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
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Postgres LISTEN/NOTIFY event")
	}
}
