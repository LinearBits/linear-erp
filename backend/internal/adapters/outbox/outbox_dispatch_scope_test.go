package outbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An event published without a company is stored under a placeholder company;
// subscribers must see it as published, or "no company" checks (broadcast to
// the whole tenant, tenant-wide plugin hooks, payload fallbacks) never match.
func TestPublishOutboxEvent_CompanylessEventIsDeliveredWithoutPlaceholder(t *testing.T) {
	t.Parallel()

	bus := events.NewBus()
	var (
		got   events.Event
		scope tenant.Scope
	)
	bus.Subscribe(events.PluginEnabled, "test.capture", func(ctx context.Context, e events.Event) error {
		got, scope = e, tenant.FromContext(ctx)
		return nil
	})
	row := pendingOutboxRow{
		id: "row-1", eventType: string(events.PluginEnabled), tenantID: "tenant-1",
		companyID: normalizeOutboxCompanyID(""), createdAt: time.Now(),
	}
	if _, err := NewPostgresOutbox(&noDeliveriesDB{}).publishOutboxEvent(context.Background(), bus, row, map[string]any{}); err != nil {
		t.Fatalf("publishOutboxEvent: %v", err)
	}
	if got.CompanyID != "" {
		t.Fatalf("event CompanyID = %q, want empty", got.CompanyID)
	}
	if scope.TenantID != "tenant-1" || scope.CompanyID != "" {
		t.Fatalf("subscriber scope = %+v, want tenant-1 with no company", scope)
	}
}

// shutdownPool fails every write issued on a cancelled context, as pgx does.
type shutdownPool struct {
	stubPool
	writes int
}

func (*shutdownPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("deliveries unavailable")
}

func (p *shutdownPool) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	if err := ctx.Err(); err != nil {
		return pgconn.CommandTag{}, err
	}
	p.writes++
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

// A shutdown that cancels the poller while the last subscriber finishes must
// not leave the row undelivered: every subscriber would run again after the
// claim lapses.
func TestFinishClaimedDelivery_MarksDeliveredAfterPollerCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bus := events.NewBus()
	bus.Subscribe(events.SaleCreated, "test.finishes", func(context.Context, events.Event) error {
		cancel()
		return nil
	})
	pool := &shutdownPool{}
	row := pendingOutboxRow{
		id: "row-1", eventType: string(events.SaleCreated), tenantID: "tenant-1", companyID: "company-1",
		payloadJSON: []byte(`{}`), createdAt: time.Now(), attempts: 1,
	}

	delivered, err := NewPostgresOutbox(pool).finishClaimedDelivery(ctx, pool, bus, row)
	if err != nil || !delivered {
		t.Fatalf("finishClaimedDelivery = (%v, %v), want the row marked delivered", delivered, err)
	}
	if pool.writes != 1 {
		t.Fatalf("writes = %d, want the delivered_at update", pool.writes)
	}
}

// A subscriber interrupted by the shutdown fails the row; the row is released
// for a prompt retry instead of waiting out the full claim lease.
func TestFinishClaimedDelivery_ReleasesFailedRowAfterPollerCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bus := events.NewBus()
	bus.Subscribe(events.SaleCreated, "test.interrupted", func(ctx context.Context, _ events.Event) error {
		cancel()
		return ctx.Err()
	})
	pool := &shutdownPool{}
	row := pendingOutboxRow{
		id: "row-1", eventType: string(events.SaleCreated), tenantID: "tenant-1", companyID: "company-1",
		payloadJSON: []byte(`{}`), createdAt: time.Now(), attempts: 1,
	}

	delivered, err := NewPostgresOutbox(pool).finishClaimedDelivery(ctx, pool, bus, row)
	if err != nil || delivered {
		t.Fatalf("finishClaimedDelivery = (%v, %v), want an undelivered row and no error", delivered, err)
	}
	if pool.writes != 1 {
		t.Fatalf("writes = %d, want the claim released for retry", pool.writes)
	}
}
