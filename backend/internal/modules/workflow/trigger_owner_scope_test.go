package workflow

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An owner who sees only their own records of a type (probeAuthz: a rep sees
// the rows they created, and not their cost) used to receive the event of
// every record of the type, whole, and so read colleagues' records in the
// workflow's runs.
func TestEventsReachTheOwnerAsTheERPShowsTheRecord(t *testing.T) {
	authz := probeAuthz()
	usePolicyAuthz(t, authz)
	f := newAdapterFixture(t, authz)
	seedProbes(f.repo)
	s := &Service{exec: NewExecutor(nodes.Default, nodes.Env{CRUD: f.adapter})}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	event := func(id string) nodes.ERPTriggerData {
		return nodes.ERPTriggerData{EntityType: probeEntity, EntityID: id, Payload: map[string]any{"entity_id": id, "name": "x", "cost": 9.0}}
	}

	theirs := event("p2")
	if reason := s.ownerSeesEventRecord(ctx, "owner-rep", probeEntity, "p2", &theirs); reason == "" {
		t.Fatal("a record outside the owner's data scope must not reach the owner")
	}
	if reason := s.ownerSeesEventRecord(ctx, "owner-rep", probeEntity, "gone", ptr(event("gone"))); reason == "" {
		t.Fatal("a record the owner cannot read must not reach the owner")
	}
	mine := event("p1")
	if reason := s.ownerSeesEventRecord(ctx, "owner-rep", probeEntity, "p1", &mine); reason != "" {
		t.Fatalf("the owner's own record must reach them: %s", reason)
	}
	if _, kept := mine.Payload["cost"]; kept || mine.Payload["name"] != "x" {
		t.Fatalf("the owner must not receive the fields they may not read: %v", mine.Payload)
	}
	everyone := event("p2")
	if reason := s.ownerSeesEventRecord(ctx, "owner-manager", probeEntity, "p2", &everyone); reason != "" || everyone.Payload["cost"] != 9.0 {
		t.Fatalf("an owner who sees every record gets the event whole: reason=%q payload=%v", reason, everyone.Payload)
	}
}

func ptr[T any](v T) *T { return &v }
