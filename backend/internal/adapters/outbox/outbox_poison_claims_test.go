package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

var errDeadLetterBegun = errors.New("dead-letter transaction begun")

// deadLetterPool records that the dead-letter path started (Begin) and stops it.
type deadLetterPool struct{ stubPool }

func (*deadLetterPool) Begin(context.Context) (pgx.Tx, error) { return nil, errDeadLetterBegun }

// A row claimed more often than the budget had its earlier claims expire
// without an outcome (the dispatcher died on it). It is dead-lettered without
// running its subscribers again.
func TestFinishClaimedDelivery_DeadLettersRowWhoseClaimsKeptExpiring(t *testing.T) {
	t.Parallel()

	ran := false
	bus := events.NewBus()
	bus.Subscribe(events.SaleCreated, "test.crashes", func(context.Context, events.Event) error {
		ran = true
		return nil
	})
	row := pendingOutboxRow{
		id: "row-1", eventType: string(events.SaleCreated), tenantID: "11111111-1111-1111-1111-111111111111",
		companyID: "company-1", payloadJSON: []byte(`{}`), createdAt: time.Now(), attempts: maxPoisonAttempts + 1,
	}
	pool := &deadLetterPool{}
	_, err := NewPostgresOutbox(pool).finishClaimedDelivery(context.Background(), pool, bus, row)
	if !errors.Is(err, errDeadLetterBegun) {
		t.Fatalf("err = %v, want the dead-letter path", err)
	}
	if ran {
		t.Fatal("the subscriber ran again on a row whose claims kept expiring")
	}
}

// Within the budget the row is still dispatched.
func TestFinishClaimedDelivery_DispatchesRowWithinBudget(t *testing.T) {
	t.Parallel()

	ran := false
	bus := events.NewBus()
	bus.Subscribe(events.SaleCreated, "test.runs", func(context.Context, events.Event) error {
		ran = true
		return nil
	})
	row := pendingOutboxRow{
		id: "row-1", eventType: string(events.SaleCreated), tenantID: "11111111-1111-1111-1111-111111111111",
		companyID: "company-1", payloadJSON: []byte(`{}`), createdAt: time.Now(), attempts: maxPoisonAttempts,
	}
	pool := &shutdownPool{}
	if _, err := NewPostgresOutbox(pool).finishClaimedDelivery(context.Background(), pool, bus, row); err != nil {
		t.Fatalf("finishClaimedDelivery: %v", err)
	}
	if !ran {
		t.Fatal("the subscriber did not run")
	}
}
