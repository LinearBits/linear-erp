package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type drawerPort struct{ svc *DefaultService }

func (p drawerPort) AdjustRegisterCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	return p.svc.AdjustRegisterCash(ctx, req)
}

// A drawer refund finance deferred while POS was unreachable (stockpost)
// arrives through the outbox under the dispatcher's scope: no user, the
// platform role, pinned to the event's tenant. POS takes it once; a session
// that closed in the meantime takes nothing; a scope without the role (what
// the subscriber built before) is refused, which dead-lettered the refund.
func TestDeferredDrawerRefundAppliesUnderTheDispatcherScope(t *testing.T) {
	dispatcher := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: tenant.FromContext(tenant.BypassContext(context.Background())).Role})
	refund := events.Event{Type: stockpost.EventRegisterCashRequested, TenantID: "t1", CompanyID: "c1", Payload: map[string]any{
		"register_id": "reg-1", "session_id": "sess-1", "type": "refund", "amount": 5.0, "reason": "settlement voided",
		"tenant_id": "t1", "company_id": "c1", "reference_type": "customer_settlement", "reference_id": "pay-1",
		"idempotency_key": "void-refund:pay-1",
	}}
	refunds := func(f closeFixture) int {
		t.Helper()
		rows, _, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"reference_id": "pay-1"}, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}

	open := newCloseFixture(t, nil)
	for range 2 { // a redelivery moves no cash twice
		if err := stockpost.ApplyRegisterCash(dispatcher, drawerPort{open.svc}, refund); err != nil {
			t.Fatalf("deferred refund under the dispatcher scope: %v", err)
		}
	}
	if n := refunds(open); n != 1 {
		t.Fatalf("refund movements = %d, want 1", n)
	}

	closed := newCloseFixture(t, map[string]any{"status": "closed"})
	if err := stockpost.ApplyRegisterCash(dispatcher, drawerPort{closed.svc}, refund); err != nil || refunds(closed) != 0 {
		t.Fatalf("a closed session must take nothing and settle the event: %v", err)
	}

	bare := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := stockpost.ApplyRegisterCash(bare, drawerPort{newCloseFixture(t, nil).svc}, refund); err == nil {
		t.Fatal("a scope without the dispatcher's role must not move cash")
	}
}
