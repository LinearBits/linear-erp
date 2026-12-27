package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// tillApprovers are the people who may approve at the till; one of them may
// not see the session.
type tillApprovers struct{ plugincaps.AuthorizationPort }

func (tillApprovers) PermissionHolders(_ context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	var out []plugincaps.PermissionHolder
	if req.Resource == "pos" && req.Action == plugincaps.ActionApprove {
		for _, user := range []string{"manager", "elsewhere", "owner"} {
			out = append(out, plugincaps.PermissionHolder{UserID: user, Ctx: tenant.WithScope(context.Background(), tenant.Scope{UserID: user})})
		}
	}
	return out, nil
}

func (tillApprovers) PassesDataScope(ctx context.Context, entity string, _ map[string]any) bool {
	return entity == "CashierSession" && tenant.FromContext(ctx).UserID != "elsewhere"
}

func TestReconciliationTellsManagersOnceWhatChangedAfterAClose(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	crud.Register("Notification", crud.NewCRUDService(crud.EntityConfig{EntityName: "Notification"},
		crud.NewCRUDPort(repo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{}))
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "kwd"})
	for id, expected := range map[string]float64{"right": 32, "changed": 30} {
		repo.Seed("CashierSession", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "closed", "session_number": "POS-" + id,
			"closed_at": "2026-09-03T10:00:00Z", "opening_balance": 10.0, "expected_balance": expected, "closing_balance": expected,
		})
	}
	job := NewReconciliationJob(&countingEntityRepo{EntityRepository: repo}, ledgerRepo{cash: map[string]float64{"right": 22, "changed": 22}}, nil, nil).
		TellBy(tillApprovers{}, testutil.NoOpTxManager{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for range 2 {
		if _, err := job.reconcileCompanyDay(ctx, "t1", "c1", "2026-09-03", time.UTC); err != nil {
			t.Fatal(err)
		}
	}
	notes, _, err := repo.List(ctx, "Notification", map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	told := map[any]int{}
	for _, note := range notes {
		told[note["auth_user_id"]]++
		if note["entity_id"] != "changed" || note["action_url"] != "/pos/sessions?record=changed" ||
			note["title"] != "Till session POS-changed no longer adds up" ||
			note["message"] != "It was closed with 30.000 KWD expected in the drawer. Its sales and cash movements now come to 32.000 KWD. "+
				"Something was added or changed after the close. Open the session to check it." {
			t.Errorf("notice %v", note)
		}
	}
	if len(told) != 2 || told["manager"] != 1 || told["owner"] != 1 {
		t.Fatalf("told %v, want the manager and the owner once each", told)
	}
}
