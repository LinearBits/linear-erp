package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCanManageSessions_UsesPermissionNotRoleName(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository()).(*DefaultService)
	cases := []struct {
		role string
		want bool
	}{
		{"manager", true},
		{"tenant_admin", true},
		{"company_admin", true},
		{"cashier", false},
		{"supervisor", false},
		{"sales_rep", false},
		{"", false},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: tc.role})
			if got := svc.canManageSessions(ctx); got != tc.want {
				t.Fatalf("canManageSessions(%q) = %v, want %v", tc.role, got, tc.want)
			}
		})
	}
}

func TestCanManageSessions_FailsClosedWithoutAuthorization(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(testutil.NewMockEntityRepository())).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	if svc.canManageSessions(ctx) {
		t.Fatal("expected no session-manage rights without an authorization provider")
	}
}

// approverAuthz allows exactly one approver user id.
type approverAuthz struct {
	authztest.DenyAll
	allowed string
}

func (a approverAuthz) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: req.UserID == a.allowed && req.Resource == posSessionManageResource && req.Action == posSessionManageAction}
}

func openSessionBinding(registerID string, amount float64) approval.Binding {
	return approval.Binding{Action: approval.ActionOpenSession, ResourceID: registerID, Amount: &amount}
}

func closeSessionBinding(sessionID string, amount float64) approval.Binding {
	return approval.Binding{Action: approval.ActionCloseSession, ResourceID: sessionID, Amount: &amount}
}

var openBinding = openSessionBinding("reg-1", 1500)

func TestVerifySessionApproval(t *testing.T) {
	approval.SetSigningSecret("pos-session-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, approverAuthz{allowed: "mgr-1"})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(testutil.NewMockEntityRepository())).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier"})

	mint := func(user, tenantID, companyID string) string {
		tok, err := approval.Issue(user, tenantID, companyID, openBinding, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	reused := mint("mgr-1", "t1", "c1")
	if _, err := svc.verifySessionApproval(ctx, reused, "", openBinding); err != nil {
		t.Fatalf("first use: %v", err)
	}

	otherRegister := openSessionBinding("reg-2", 1500)
	otherAmount := openSessionBinding("reg-1", 9000)
	closeBinding := closeSessionBinding("sess-1", 20)
	cases := []struct {
		name    string
		token   string
		want2   *approval.Binding
		want    string
		wantErr bool
	}{
		{"no token", "", nil, "", false},
		{"valid manager token", mint("mgr-1", "t1", "c1"), nil, "mgr-1", false},
		{"approver lacks permission", mint("cashier-2", "t1", "c1"), nil, "", true},
		{"other company", mint("mgr-1", "t1", "c2"), nil, "", true},
		{"other register", mint("mgr-1", "t1", "c1"), &otherRegister, "", true},
		{"other amount", mint("mgr-1", "t1", "c1"), &otherAmount, "", true},
		{"open token used for close", mint("mgr-1", "t1", "c1"), &closeBinding, "", true},
		{"forged", "abc.def", nil, "", true},
		{"replayed", reused, nil, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := openBinding
			if tc.want2 != nil {
				want = *tc.want2
			}
			got, err := svc.verifySessionApproval(ctx, tc.token, "", want)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if err != nil && !apperr.IsForbidden(err) {
				t.Fatalf("expected forbidden, got %v", err)
			}
			if got != tc.want {
				t.Fatalf("approver=%q want %q", got, tc.want)
			}
		})
	}
}

// realAuthzWithApprover is the real RBAC port, except that Authorize treats
// approver as the only user allowed to approve.
type realAuthzWithApprover struct {
	plugincaps.AuthorizationPort
	approver string
}

func (a realAuthzWithApprover) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: req.UserID == a.approver}
}

// TestOpenSession_ManagerApprovalFlow: when the open policy requires
// a manager (e.g. a tenant rule for a cashier float above 5000), an open
// without a token fails with the approval-required marker the POS routes to
// the approval dialog, and the retry with a verified token opens the session.
func TestOpenSession_ManagerApprovalFlow(t *testing.T) {
	approval.SetSigningSecret("pos-session-open-approval-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-a", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
	seedCashierEmployee(repo, "emp-u1", "u1")
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, realAuthzWithApprover{AuthorizationPort: authztest.RealAuthorizationPort(), approver: "mgr-1"})
	reg.Register(plugincaps.CapFinancePost, &recordingFinancePost{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg, TxMgr: testutil.NoOpTxManager{}}), testPOSRepo(repo)).(*DefaultService)
	overridePort(reg, plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(repo)))

	ctx := ctxWithSessionLogic(t, map[string]any{
		"allowed": true, "require_manager": true,
		"rejection_reason": "A manager must approve an opening float above 5000",
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	req := types.OpenSessionRequest{RegisterID: "reg-a", OpeningBalance: 6000}

	_, err := svc.OpenSession(ctx, req)
	var ae *apperr.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("want approval-required error, got %v", err)
	}
	if d, _ := ae.Details.(map[string]any); d["reason"] != sessionOpenApprovalRequiredReason {
		t.Fatalf("missing approval-required marker: %#v", ae)
	}
	tok, err := approval.Issue("mgr-1", "t1", "c1", openSessionBinding("reg-a", 6000), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req.ApprovalToken = tok
	out, err := svc.OpenSession(ctx, req)
	if err != nil {
		t.Fatalf("open with verified approval: %v", err)
	}
	if out.Session.Status != "open" || out.Session.CashierID != "emp-u1" {
		t.Fatalf("session = %+v", out.Session)
	}
}

// seedCashierEmployee seeds an active employee of t1/c1 linked to userID.
func seedCashierEmployee(repo *testutil.MockEntityRepository, employeeID, userID string) {
	repo.Seed("Employee", map[string]any{
		"id": employeeID, "user_id": userID, "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
}
