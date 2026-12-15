package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type accountsByID struct {
	plugincaps.UserLookupPort
	rows map[string]map[string]any
}

func (a accountsByID) FindByID(_ context.Context, id string) (map[string]any, error) {
	return a.rows[id], nil
}

// The decision names the approver the server signed in, whatever name the
// approver's screen sent.
func TestRemoteApproval_DecisionNamesTheSignedInApprover(t *testing.T) {
	svc, store := newRemoteApprovalService(t)
	hr := testutil.NewMockEntityRepository()
	hr.Seed("Employee", map[string]any{"id": "emp-mgr", "user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Mona Manager"})
	svc.hrLookup = plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(hr))
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapUserLookup, plugincaps.UserLookupPort(accountsByID{rows: map[string]map[string]any{
		"owner-1": {"id": "owner-1", "full_name": "Omar Owner", "email": "omar@example.test"},
	}}))
	svc.userRoles = pluginkit.NewPort(registry, pluginkit.UserLookupCapability)
	cashier := remoteApprovalCtx("cashier-1", "cashier")

	for approver, want := range map[string]string{"mgr-1": "Mona Manager", "owner-1": "Omar Owner", "sup-9": ""} {
		created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"})
		if err != nil {
			t.Fatal(err)
		}
		id := created["id"].(string)
		if _, err := svc.DecideRemoteApproval(remoteApprovalCtx(approver, "manager"), RemoteApprovalDecisionInput{
			ID: id, Decision: "reject", ApproverName: "The Regional Director",
		}); err != nil {
			t.Fatal(err)
		}
		if got := store.rows[id].Payload["decided_by_name"]; got != want {
			t.Fatalf("%s decided as %q, want %q", approver, got, want)
		}
	}
}
