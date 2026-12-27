package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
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

type fakeDrawer struct {
	reqs []plugincaps.AdjustRegisterCashOpsRequest
	err  error
}

func (f *fakeDrawer) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	f.reqs = append(f.reqs, req)
	return nil, f.err
}

func pettyCashService(t *testing.T, drawer *fakeDrawer) (*DefaultService, *trackingFinanceRepo, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-1", "status": "open"})
	finance := &trackingFinanceRepo{financeRepoForAccountingTests: &financeRepoForAccountingTests{
		accountsByType: map[string]string{"general_expense": "exp-1", "cash": "cash-1"},
		entityRepo:     crud.NewCRUDPort(mock),
	}}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapPOSSessionOps, plugincaps.POSSessionOpsPort(drawer))
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}, Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance).(*DefaultService)
	svc.authz = allowAllAuthz{}
	return svc, finance, mock, ctx
}

// expenseApprovers lets only the named users approve expenses.
type expenseApprovers struct {
	authztest.DenyAll
	users map[string]bool
}

func (a expenseApprovers) CheckPermission(ctx context.Context, _, _ string) error {
	if a.users[tenant.FromContext(ctx).UserID] {
		return nil
	}
	return apperr.Forbidden("no")
}

func (a expenseApprovers) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	if a.users[req.UserID] && req.Resource == "expense" && req.Action == plugincaps.ActionApprove {
		return plugincaps.RoleLimits{}, nil
	}
	return plugincaps.RoleLimits{}, apperr.Forbidden("no")
}

// A cashier who may not approve expenses pays one out only with a manager's
// approval bound to the session and amount; the manager is recorded.
func TestRecordPettyCashExpense_Approval(t *testing.T) {
	approval.SetSigningSecret("petty-cash-test-secret-material-32ch")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	mint := func(approver, session string, amount float64) string {
		tok, err := approval.Issue(approver, "t1", "c1", approval.Binding{Action: approval.ActionPettyCash, ResourceID: session, Amount: &amount}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	req := func(key, token string) types.RecordPettyCashExpenseRequest {
		return types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Amount: 20, Description: "Milk", IdempotencyKey: key, ApprovalToken: token}
	}
	reason := func(err error) any {
		var ae *apperr.AppError
		if !errors.As(err, &ae) {
			return nil
		}
		d, _ := ae.Details.(map[string]any)
		return d["reason"]
	}
	drawer := &fakeDrawer{}
	svc, _, mock, ctx := pettyCashService(t, drawer)
	svc.authz = expenseApprovers{users: map[string]bool{"mgr": true}}

	if _, err := svc.RecordPettyCashExpense(ctx, req("k-1", "")); reason(err) != "approval_required" {
		t.Fatalf("err = %v, want approval_required", err)
	}
	for name, tok := range map[string]string{
		"another amount":        mint("mgr", "sess-1", 25),
		"another session":       mint("mgr", "sess-2", 20),
		"an approver who can't": mint("clerk", "sess-1", 20),
		"the cashier's own":     mint("u1", "sess-1", 20),
	} {
		if _, err := svc.RecordPettyCashExpense(ctx, req("k-1", tok)); reason(err) != "approval_refused" {
			t.Fatalf("%s: err = %v, want approval_refused", name, err)
		}
	}
	out, err := svc.RecordPettyCashExpense(ctx, req("k-1", mint("mgr", "sess-1", 20)))
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Expense", crud.Stringify(out["expense"].(map[string]any)["id"]))
	if stored["approved_by"] != "mgr" || len(drawer.reqs) != 1 {
		t.Fatalf("expense = %+v, drawer = %d", stored, len(drawer.reqs))
	}
}

// A petty cash expense is the expense, its journal and the drawer pay-out in
// one call; a retry records nothing twice.
func TestRecordPettyCashExpense(t *testing.T) {
	drawer := &fakeDrawer{}
	svc, finance, mock, ctx := pettyCashService(t, drawer)
	req := types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Amount: 12.35, Description: "Milk", IdempotencyKey: "k-1"}
	fraction := req
	fraction.Amount, fraction.IdempotencyKey = 12.345, "k-fraction"
	if _, err := svc.RecordPettyCashExpense(ctx, fraction); !apperr.IsBadRequest(err) || finance.createCalls != 0 || len(drawer.reqs) != 0 {
		t.Fatalf("12.345: got %v, want validation error and nothing booked", err)
	}

	out, err := svc.RecordPettyCashExpense(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	exp := out["expense"].(map[string]any)
	stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Expense", crud.Stringify(exp["id"]))
	if stored["status"] != "paid" || stored["amount"] != 12.35 || stored["category"] != "Petty Cash" {
		t.Fatalf("expense = %+v", stored)
	}
	if finance.createCalls != 1 || finance.journal.ReferenceType != "expense" || finance.journal.TotalDebit != 12.35 {
		t.Fatalf("journal = %+v (calls %d)", finance.journal, finance.createCalls)
	}
	if len(drawer.reqs) != 1 || drawer.reqs[0].Type != "expense" || drawer.reqs[0].RegisterID != "reg-1" || drawer.reqs[0].Amount != 12.35 {
		t.Fatalf("drawer = %+v", drawer.reqs)
	}

	again, err := svc.RecordPettyCashExpense(ctx, req)
	if err != nil || again["already_recorded"] != true || finance.createCalls != 1 || len(drawer.reqs) != 1 {
		t.Fatalf("retry recorded again: %+v %v calls=%d drawer=%d", again, err, finance.createCalls, len(drawer.reqs))
	}
	changedSession := req
	changedSession.SessionID = "sess-2"
	changedAmount := req
	changedAmount.Amount = 13
	changedDescription := req
	changedDescription.Description = "Bread"
	for name, changed := range map[string]types.RecordPettyCashExpenseRequest{
		"session": changedSession, "amount": changedAmount, "description": changedDescription,
	} {
		if _, err := svc.RecordPettyCashExpense(ctx, changed); apperr.ToCode(err) != apperr.CodeConflict {
			t.Errorf("changed %s with same key: err = %v, want conflict", name, err)
		}
	}
	if finance.createCalls != 1 || len(drawer.reqs) != 1 {
		t.Fatalf("changed retries made another payout: journals=%d drawer=%d", finance.createCalls, len(drawer.reqs))
	}
}

// Cash that leaves the drawer late in the evening is an expense of that day, as
// its journal is.
func TestRecordPettyCashExpense_IsOfTheShopsDay(t *testing.T) {
	// At any time the day of one of the two is not the day in UTC.
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		svc, finance, mock, ctx := pettyCashService(t, &fakeDrawer{})
		mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": zone})
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		out, err := svc.RecordPettyCashExpense(ctx, types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Amount: 5, Description: "Milk", IdempotencyKey: "k-1"})
		if err != nil {
			t.Fatal(err)
		}
		expense, _ := out["expense"].(map[string]any)
		paidAt, _ := expense["paid_at"].(time.Time)
		want := localAccountingDay(paidAt, loc)
		if day, _ := expense["expense_date"].(time.Time); !day.Equal(want) {
			t.Errorf("%s: the expense is of %v, want %v", zone, expense["expense_date"], want)
		}
		if day := finance.journal.JournalDate; day == nil || !day.Equal(want) {
			t.Errorf("%s: its journal is of %v, want %v", zone, day, want)
		}
	}
}

func TestRecordPettyCashExpense_Refusals(t *testing.T) {
	cases := []struct {
		name string
		req  types.RecordPettyCashExpenseRequest
		err  error
	}{
		{"no session", types.RecordPettyCashExpenseRequest{Amount: 5, Description: "x", IdempotencyKey: "k"}, nil},
		{"unknown session", types.RecordPettyCashExpenseRequest{SessionID: "nope", Amount: 5, Description: "x", IdempotencyKey: "k"}, nil},
		{"zero amount", types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Description: "x", IdempotencyKey: "k"}, nil},
		{"drawer refuses", types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Amount: 5, Description: "x", IdempotencyKey: "k"}, errors.New("session closed")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, _, _, ctx := pettyCashService(t, &fakeDrawer{err: c.err})
			if _, err := svc.RecordPettyCashExpense(ctx, c.req); err == nil {
				t.Fatal("expected a refusal")
			}
		})
	}
}

// A till-paid expense is cancelled while its drawer session is open: its
// journal is reversed and the cash goes back into that drawer. Once the
// session is closed and counted, it is refused.
func TestCancelPettyCashExpense_PutsTheCashBack(t *testing.T) {
	drawer := &fakeDrawer{}
	svc, _, mock, ctx := pettyCashService(t, drawer)
	record := func(key string) string {
		t.Helper()
		out, err := svc.RecordPettyCashExpense(ctx, types.RecordPettyCashExpenseRequest{SessionID: "sess-1", Amount: 12.35, Description: "Milk", IdempotencyKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return crud.Stringify(out["expense"].(map[string]any)["id"])
	}
	id := record("k-cancel")
	if _, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: id}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if len(drawer.reqs) != 2 {
		t.Fatalf("drawer movements = %+v, want the payout and the cash back", drawer.reqs)
	}
	back := drawer.reqs[1]
	if back.Type != "pay_in" || back.Amount != 12.35 || back.SessionID != "sess-1" || back.RegisterID != "reg-1" ||
		back.ReferenceType != "expense" || back.ReferenceID != id || back.IdempotencyKey == "" {
		t.Fatalf("cash back = %+v", back)
	}
	if stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Expense", id); stored["status"] != "cancelled" {
		t.Fatalf("expense = %+v, want cancelled", stored)
	}

	closed := record("k-closed")
	if _, err := crud.NewCRUDPort(mock).Update(ctx, "CashierSession", "sess-1", map[string]any{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: closed}); !apperr.IsBadRequest(err) || len(drawer.reqs) != 3 {
		t.Fatalf("cancel on a closed session: err = %v, drawer = %d; want refused with no cash moved", err, len(drawer.reqs))
	}
}
