package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type fakeRemoteApprovalStore struct {
	types.POSRepository
	rows map[string]types.RemoteApproval
}

func (f *fakeRemoteApprovalStore) CreateRemoteApproval(_ context.Context, _, _ string, req types.RemoteApproval) error {
	f.rows[req.ID] = req
	return nil
}

func (f *fakeRemoteApprovalStore) LockRemoteApproval(_ context.Context, _, _, id string) (types.RemoteApproval, error) {
	row, ok := f.rows[id]
	if !ok {
		return types.RemoteApproval{}, apperr.NotFound("ApprovalWorkflow", id)
	}
	payload := map[string]any{}
	for k, v := range row.Payload {
		payload[k] = v
	}
	row.Payload = payload
	return row, nil
}

func (f *fakeRemoteApprovalStore) UpdateRemoteApproval(_ context.Context, _, _ string, req types.RemoteApproval, _ map[string]any) error {
	f.rows[req.ID] = req
	return nil
}

func remoteApprovalCtx(userID, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
}

func newRemoteApprovalService(t *testing.T) (*DefaultService, *fakeRemoteApprovalStore) {
	t.Helper()
	approval.SetSigningSecret("pos-remote-approval-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	svc := newPOSTestService(testutil.NewMockEntityRepository()).(*DefaultService)
	store := &fakeRemoteApprovalStore{rows: map[string]types.RemoteApproval{}}
	svc.posRepo = store
	return svc, store
}

func isAppErr(err error, kind func(error) bool) bool { return err != nil && kind(err) }

func TestRemoteApproval_ApproveAndClaimOnce(t *testing.T) {
	svc, _ := newRemoteApprovalService(t)
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	manager := remoteApprovalCtx("mgr-1", "manager")

	amount := 42.5
	created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1", ApprovalAmount: &amount,
		Metadata: map[string]any{"reason": "customer changed mind", "requested_by": "spoofed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)

	pending, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id})
	if err != nil || pending["status"] != "pending" || pending["approval_token"] != nil {
		t.Fatalf("pending claim = %v, %v", pending, err)
	}

	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{
		ID: id, Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1", ApprovalAmount: &amount,
	}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{
		ID: id, Decision: "reject",
	}); !isAppErr(err, apperr.IsConflict) {
		t.Fatalf("second decision = %v, want conflict", err)
	}

	if _, err := svc.ClaimRemoteApproval(remoteApprovalCtx("cashier-2", "cashier"), RemoteApprovalClaimInput{ID: id}); !isAppErr(err, apperr.IsForbidden) {
		t.Fatalf("claim by another user = %v, want forbidden", err)
	}
	got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id})
	if err != nil || got["status"] != "approved" {
		t.Fatalf("claim = %v, %v", got, err)
	}
	tok, _ := got["approval_token"].(string)
	if tok == "" {
		t.Fatal("approved claim returned no token")
	}
	if _, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id}); !isAppErr(err, apperr.IsConflict) {
		t.Fatalf("second claim = %v, want conflict", err)
	}

	void := approval.Binding{Action: approval.ActionVoidSale, ResourceID: "sale-1"}
	if _, err := approval.Consume(remoteApprovalCtx("cashier-2", "cashier"), tok, "t1", "c1", void, time.Now()); !errors.Is(err, approval.ErrBinding) {
		t.Fatalf("token spent by another user = %v, want ErrBinding", err)
	}
	claims, err := approval.Consume(cashier, tok, "t1", "c1", void, time.Now())
	if err != nil || claims.ApproverUserID != "mgr-1" || claims.Amount == nil || *claims.Amount != amount {
		t.Fatalf("consume = %+v, %v", claims, err)
	}
}

func TestRemoteApproval_Rules(t *testing.T) {
	amount := 10.0
	other := 11.0
	cases := []struct {
		name    string
		request RemoteApprovalRequestInput
		decider string
		role    string
		shown   RemoteApprovalDecisionInput
		want    func(error) bool
	}{
		{
			name:    "cashier cannot approve",
			request: RemoteApprovalRequestInput{ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"},
			decider: "cashier-9", role: "cashier",
			shown: RemoteApprovalDecisionInput{Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"},
			want:  apperr.IsForbidden,
		},
		{
			name:    "no self approval",
			request: RemoteApprovalRequestInput{ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"},
			decider: "cashier-1", role: "manager",
			shown: RemoteApprovalDecisionInput{Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"},
			want:  apperr.IsForbidden,
		},
		{
			name:    "approver saw another amount",
			request: RemoteApprovalRequestInput{ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: "reg-1", ApprovalAmount: &amount},
			decider: "mgr-1", role: "manager",
			shown: RemoteApprovalDecisionInput{Decision: "approve", ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: "reg-1", ApprovalAmount: &other},
			want:  apperr.IsConflict,
		},
		{
			name:    "approver saw another resource",
			request: RemoteApprovalRequestInput{ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"},
			decider: "mgr-1", role: "manager",
			shown: RemoteApprovalDecisionInput{Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-2"},
			want:  apperr.IsConflict,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newRemoteApprovalService(t)
			created, err := svc.RequestRemoteApproval(remoteApprovalCtx("cashier-1", "cashier"), tc.request)
			if err != nil {
				t.Fatal(err)
			}
			tc.shown.ID = created["id"].(string)
			_, err = svc.DecideRemoteApproval(remoteApprovalCtx(tc.decider, tc.role), tc.shown)
			if !isAppErr(err, tc.want) {
				t.Fatalf("decide = %v", err)
			}
			if row := store.rows[tc.shown.ID]; row.Status != "pending" || row.Payload["approval_token"] != nil {
				t.Fatalf("rejected decision changed the request: %+v", row)
			}
		})
	}
}

func TestRemoteApproval_RequestValidation(t *testing.T) {
	svc, _ := newRemoteApprovalService(t)
	negative := -1.0
	cases := []struct {
		name string
		in   RemoteApprovalRequestInput
	}{
		{"mfa enrollment is never remote", RemoteApprovalRequestInput{ApprovalAction: approval.ActionMFAEnrollment}},
		{"unknown action", RemoteApprovalRequestInput{ApprovalAction: "give_discount"}},
		{"negative amount", RemoteApprovalRequestInput{ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: "reg-1", ApprovalAmount: &negative}},
		{"no bound resource", RemoteApprovalRequestInput{ApprovalAction: approval.ActionResetGiftCardPIN}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.RequestRemoteApproval(remoteApprovalCtx("cashier-1", "cashier"), tc.in); !isAppErr(err, apperr.IsBadRequest) {
				t.Fatalf("err = %v, want validation", err)
			}
		})
	}
}

func TestRemoteApproval_RejectedHasNoToken(t *testing.T) {
	svc, _ := newRemoteApprovalService(t)
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	if _, err := svc.DecideRemoteApproval(remoteApprovalCtx("mgr-1", "manager"), RemoteApprovalDecisionInput{ID: id, Decision: "reject", Reason: " ten percent at most "}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id})
	if err != nil || got["status"] != "rejected" || got["approval_token"] != nil || got["decision_reason"] != "ten percent at most" {
		t.Fatalf("claim = %v, %v", got, err)
	}
}

func TestRemoteApproval_CashOutRejectionRequiresReason(t *testing.T) {
	svc, _ := newRemoteApprovalService(t)
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	amt := 500.0
	created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionCashOut, ApprovalResourceID: "sess-1", ApprovalAmount: &amt,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	_, err = svc.DecideRemoteApproval(remoteApprovalCtx("mgr-1", "manager"), RemoteApprovalDecisionInput{ID: id, Decision: "reject"})
	if !isAppErr(err, apperr.IsBadRequest) {
		t.Fatalf("cash-out reject without reason = %v, want validation error", err)
	}
}

// Gift-card PIN resets and offline-return resolutions can be approved off-till;
// the token is bound to the card / return key the cashier asked about.
func TestRemoteApproval_BoundToRequestedResource(t *testing.T) {
	cases := []struct {
		action, resource, other string
	}{
		{approval.ActionResetGiftCardPIN, "card-1", "card-2"},
		{approval.ActionResolveOfflineReturn, "ret-key-1", "ret-key-2"},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			svc, _ := newRemoteApprovalService(t)
			cashier := remoteApprovalCtx("cashier-1", "cashier")
			created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
				ApprovalAction: tc.action, ApprovalResourceID: tc.resource,
			})
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			id := created["id"].(string)
			if _, err := svc.DecideRemoteApproval(remoteApprovalCtx("mgr-1", "manager"), RemoteApprovalDecisionInput{
				ID: id, Decision: "approve", ApprovalAction: tc.action, ApprovalResourceID: tc.resource,
			}); err != nil {
				t.Fatalf("approve: %v", err)
			}
			got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id})
			tok, _ := got["approval_token"].(string)
			if err != nil || tok == "" {
				t.Fatalf("claim = %v, %v", got, err)
			}
			if _, err := approval.Consume(cashier, tok, "t1", "c1", approval.Binding{Action: tc.action, ResourceID: tc.other}, time.Now()); !errors.Is(err, approval.ErrBinding) {
				t.Fatalf("token spent on another resource = %v, want ErrBinding", err)
			}
			claims, err := approval.Consume(cashier, tok, "t1", "c1", approval.Binding{Action: tc.action, ResourceID: tc.resource}, time.Now())
			if err != nil || claims.ApproverUserID != "mgr-1" {
				t.Fatalf("consume = %+v, %v", claims, err)
			}
		})
	}
}

// The cashier who closes the dialog withdraws the request: it leaves the
// approvers' list, cannot be decided any more and hands out no token. A till
// cashier has no grant on the approval entity, so this is the only way.
func TestRemoteApproval_RequesterCancels(t *testing.T) {
	svc, store := newRemoteApprovalService(t)
	var closed []string
	approvalchain.SetPublisher(func(_ context.Context, eventType events.Type, id string, payload map[string]any) error {
		if eventType == events.ApprovalDecided {
			closed = append(closed, id+" "+payload["status"].(string))
		}
		return nil
	})
	t.Cleanup(func() { approvalchain.SetPublisher(nil) })
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	manager := remoteApprovalCtx("mgr-1", "manager")
	request := func() string {
		t.Helper()
		created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
			ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1",
		})
		if err != nil {
			t.Fatal(err)
		}
		return created["id"].(string)
	}

	id := request()
	if _, err := svc.ClaimRemoteApproval(remoteApprovalCtx("cashier-2", "cashier"), RemoteApprovalClaimInput{ID: id, Cancel: true}); !isAppErr(err, apperr.IsForbidden) {
		t.Fatalf("cancel by another user = %v, want forbidden", err)
	}
	got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id, Cancel: true})
	if err != nil || got["status"] != "cancelled" || store.rows[id].Status != "cancelled" {
		t.Fatalf("cancel = %v, %v, stored %q", got, err, store.rows[id].Status)
	}
	// Whoever was asked is told it no longer waits.
	if len(closed) != 1 || closed[0] != id+" cancelled" {
		t.Fatalf("closed = %v", closed)
	}
	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{ID: id, Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"}); !isAppErr(err, apperr.IsConflict) {
		t.Fatalf("deciding a cancelled request = %v, want conflict", err)
	}

	// Approved while the cashier was closing the dialog: the approval is withdrawn uncollected.
	id = request()
	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{ID: id, Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1"}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id, Cancel: true}); err != nil || got["status"] != "cancelled" || got["approval_token"] != nil {
		t.Fatalf("cancel of an uncollected approval = %v, %v", got, err)
	}
	if got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id}); err != nil || got["status"] != "cancelled" || got["approval_token"] != nil {
		t.Fatalf("claim after cancel = %v, %v", got, err)
	}

	// A rejected request is reported as it is.
	id = request()
	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{ID: id, Decision: "reject"}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id, Cancel: true}); err != nil || got["status"] != "rejected" {
		t.Fatalf("cancel of a rejected request = %v, %v", got, err)
	}
}

func TestRemoteApproval_ExpiresUnanswered(t *testing.T) {
	svc, store := newRemoteApprovalService(t)
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	manager := remoteApprovalCtx("mgr-1", "manager")
	created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := created["id"].(string)
	row := store.rows[id]
	meta := row.Payload["metadata"].(map[string]any)
	meta["submitted_at"] = time.Now().UTC().Add(-remoteApprovalTTL - time.Minute).Format(time.RFC3339)
	store.rows[id] = row

	if _, err := svc.DecideRemoteApproval(manager, RemoteApprovalDecisionInput{
		ID: id, Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1",
	}); !isAppErr(err, apperr.IsConflict) {
		t.Fatalf("approve after expiry = %v, want conflict", err)
	}
	got, err := svc.ClaimRemoteApproval(cashier, RemoteApprovalClaimInput{ID: id})
	if err != nil || got["status"] != remoteApprovalExpired || got["approval_token"] != nil {
		t.Fatalf("claim after expiry = %v, %v", got, err)
	}
	if store.rows[id].Status != remoteApprovalExpired {
		t.Fatalf("stored status = %q, want expired", store.rows[id].Status)
	}
}

// What the approver is shown comes from the server, not the requesting till:
// the amount is the bound amount (an unbound one is not shown at all) and the
// requester is the signed-in user. Otherwise a till could show "EGP 5" from
// another cashier while the approval it collects is bound to 500.
func TestRemoteApproval_ShowsTheBoundRequest(t *testing.T) {
	svc, store := newRemoteApprovalService(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "emp-1", "user_id": "cashier-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Test Cashier"})
	svc.hrLookup = plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(repo))
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	spoofed := map[string]any{"reason": "Loyal customer", "amount": 5, "cashier_name": "Mona Manager", "cashier_id": "mgr-1"}

	bound := 500.0
	created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionApplyDiscount, ApprovalResourceID: "sess-1", ApprovalAmount: &bound, Metadata: spoofed,
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := store.rows[created["id"].(string)].Payload["metadata"].(map[string]any)
	if meta["amount"] != bound || meta["cashier_name"] != "Test Cashier" || meta["cashier_id"] != "cashier-1" || meta["reason"] != "Loyal customer" {
		t.Fatalf("metadata shown to the approver = %v", meta)
	}

	created, err = svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1", Metadata: spoofed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if meta := store.rows[created["id"].(string)].Payload["metadata"].(map[string]any); meta["amount"] != nil {
		t.Fatalf("an amount the approval is not bound to is shown: %v", meta["amount"])
	}

	// A void shows the voided sale's total, read from the sale.
	sales := testutil.NewMockEntityRepository()
	sales.Seed("Sale", map[string]any{"id": "sale-2", "tenant_id": "t1", "company_id": "c1", "total": 120.0})
	svc.deps.CRUD = crud.NewCRUDPort(sales)
	created, err = svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-2", Metadata: spoofed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if meta := store.rows[created["id"].(string)].Payload["metadata"].(map[string]any); meta["amount"] != 120.0 {
		t.Fatalf("a void shows %v, want the sale total 120", meta["amount"])
	}

	svc.hrLookup = nil
	created, err = svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1", Metadata: spoofed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if meta := store.rows[created["id"].(string)].Payload["metadata"].(map[string]any); meta["cashier_name"] != nil {
		t.Fatalf("a requester name the server could not confirm is shown: %v", meta["cashier_name"])
	}
}

// The approver reads which rule of the company sent the cashier to them, by the
// name the company knows it under.
func TestRemoteApproval_KeepsTheRuleThatAskedForIt(t *testing.T) {
	for source, want := range map[string]any{"company": "discounts by hand", "platform": nil} {
		svc, store := newRemoteApprovalService(t)
		runner.Register(&titledRule{own: source == "company"})
		t.Cleanup(func() { runner.Register(nil) })
		created, err := svc.RequestRemoteApproval(remoteApprovalCtx("cashier-1", "cashier"), RemoteApprovalRequestInput{
			ApprovalAction: approval.ActionApplyDiscount, ApprovalResourceID: "sess-1",
			Metadata: map[string]any{"rule": "pos.overring.policy", "rule_title": "Approved by the owner"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if meta := store.rows[created["id"].(string)].Payload["metadata"].(map[string]any); meta["rule_title"] != want || (want != nil) != (meta["rule"] == "pos.overring.policy") {
			t.Fatalf("%s rule: the approver reads %v", source, meta)
		}
	}
}

type titledRule struct {
	stubPOSLogicExecutor
	own bool
}

func (r *titledRule) Own(context.Context, string) (bool, error) { return r.own, nil }
func (r *titledRule) Title(string) string                       { return "discounts by hand" }
