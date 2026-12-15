package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Entry actions write through the raw port; each move is still published as
// the record change, so a workflow on "commission entry → approved" starts.
func TestApproveCommissionEntries_PublishesStatusChange(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{scopedEntry("e1", "sale", "pending", 10, nil)}
	svc := actionService(f, &fakeFinance{}, true)
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.Register(commissionstypes.EntityCommissionEntry, crud.NewEntityService(commissionstypes.EntityCommissionEntry, "test", svc.deps))
	var published []events.Event
	svc.deps.EventBus.Subscribe(events.EntityStatusChanged, "commissions-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})

	out, err := svc.ApproveCommissionEntries(scopedCtx("mgr"), CommissionEntriesInput{IDs: []string{"e1"}})
	if err != nil || out.Succeeded != 1 {
		t.Fatalf("approve = %+v, %v", out, err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "e1" || e.Payload["entity_type"] != commissionstypes.EntityCommissionEntry ||
		e.Payload[events.PayloadOldStatus] != "pending" || e.Payload[events.PayloadNewStatus] != "approved" ||
		e.Payload["approved_by"] != "mgr" || e.CompanyID != "c1" {
		t.Fatalf("event = %s %v (company %q)", e.EntityID, e.Payload, e.CompanyID)
	}

	// Approving again is a no-op and publishes nothing.
	if _, err := svc.ApproveCommissionEntries(scopedCtx("mgr"), CommissionEntriesInput{IDs: []string{"e1"}}); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("a replay published %d more events", len(published)-1)
	}
}
