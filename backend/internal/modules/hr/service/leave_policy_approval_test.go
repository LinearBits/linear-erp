package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// waitingLeave seeds three working days of leave (Sun 7 - Tue 9 March 2027) of
// an employee who has left days of the year, sent on 1 March.
func waitingLeave(t *testing.T, left float64, filedBy string) *testutil.MockEntityRepository {
	t.Helper()
	repo := leaveFixture(t, "pending", day(2027, 3, 7), day(2027, 3, 9))
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "status": "pending",
		"leave_type_id": "annual", "start_date": day(2027, 3, 7), "end_date": day(2027, 3, 9), "days": 3.0,
		"created_at": time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC), "created_by_id": filedBy,
		"raw_payload": map[string]any{"deduct_pay": false, "note": "kept"},
	})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "lb1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
		"leave_type_id": "annual", "year": 2027, "balance": left, "used_days": 21 - left,
	})
	return repo
}

func stored(t *testing.T, repo *testutil.MockEntityRepository, entity, id string) map[string]any {
	t.Helper()
	row, err := repo.Get(t.Context(), entity, id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// A rule of the company's own is asked again when leave is approved, by the
// balance of that moment and by how the request was sent, not by who approves
// it and when.
func TestApprovalAsksTheCompanysLeaveRuleAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		filedBy string
		byHR    bool
	}{
		"sent by the employee": {"staff-user", false},
		"booked by HR":         {"hr-user", true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := waitingLeave(t, 5, tc.filedBy)
			svc := newLeaveTestService(repo)
			ctx := testutil.AdminContext(t)
			rule := &leavePolicyExecutor{output: map[string]any{"allowed": false, "reason": "stock_count_week"}}
			runner.Register(rule)
			t.Cleanup(func() { runner.Register(nil) })

			_, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"})
			if err == nil || !strings.Contains(err.Error(), "stock count week") {
				t.Fatalf("approval past the rule: err = %v", err)
			}
			if leave := stored(t, repo, "LeaveRequest", "lr1"); leave["status"] != "pending" {
				t.Fatalf("leave after the refusal = %v", leave)
			}
			if balance := stored(t, repo, "LeaveBalance", "lb1"); balance["balance"] != 5.0 {
				t.Fatalf("balance after the refusal = %v", balance)
			}
			in := rule.inputs[0]
			if in["requested_days"] != 3.0 || in["balance_available"] != 5.0 || in["notice_days"] != 6 || in["requested_by_hr"] != tc.byHR {
				t.Fatalf("the rule was asked with %v", in)
			}

			rule.output = map[string]any{"allowed": true, "deduct_pay": true}
			if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
				t.Fatal(err)
			}
			leave := stored(t, repo, "LeaveRequest", "lr1")
			payload, _ := leave["raw_payload"].(map[string]any)
			if leave["status"] != "approved" || payload["deduct_pay"] != true || payload["note"] != "kept" || len(logicinvoke.DecisionsFromPayload(payload)) != 1 {
				t.Fatalf("approved leave = %v", leave)
			}
		})
	}
}

// Leave the company's rule allows beyond the balance is approved: it takes what
// is left, and cancelling gives back exactly that.
func TestApprovalOfLeaveTheRuleAllowsOverTheBalance(t *testing.T) {
	for name, left := range map[string]float64{"some days left": 2, "none left": 0} {
		t.Run(name, func(t *testing.T) {
			repo := waitingLeave(t, left, "staff-user")
			svc := newLeaveTestService(repo)
			ctx := testutil.AdminContext(t)
			runner.Register(&leavePolicyExecutor{output: map[string]any{"allowed": true, "deduct_pay": true}})
			t.Cleanup(func() { runner.Register(nil) })

			if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
				t.Fatal(err)
			}
			if balance := stored(t, repo, "LeaveBalance", "lb1"); balance["balance"] != 0.0 || balance["used_days"] != 21.0 {
				t.Fatalf("balance = %v, want nothing left", balance)
			}
			if leave := stored(t, repo, "LeaveRequest", "lr1"); leave["days"] != 3.0 {
				t.Fatalf("approved leave = %v, want its three days", leave)
			}
			if _, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err != nil {
				t.Fatal(err)
			}
			if balance := stored(t, repo, "LeaveBalance", "lb1"); balance["balance"] != left {
				t.Fatalf("balance after cancelling = %v, want %v again", balance, left)
			}
		})
	}
}

// Without a rule of the company's own, approval is what it was: the balance
// alone decides, and the built-in notice is not counted from the approval.
func TestApprovalWithoutARuleOfTheCompanysOwn(t *testing.T) {
	for name, rule := range map[string]*leavePolicyExecutor{
		"no rule":           nil,
		"the built-in rule": {platform: true, output: map[string]any{"allowed": false, "reason": "short_notice", "deduct_pay": true}},
	} {
		t.Run(name, func(t *testing.T) {
			if rule != nil {
				runner.Register(rule)
				t.Cleanup(func() { runner.Register(nil) })
			}
			ctx := testutil.AdminContext(t)
			repo := waitingLeave(t, 2, "staff-user")
			_, err := newLeaveTestService(repo).ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"})
			if err == nil || !strings.Contains(err.Error(), "insufficient leave balance") {
				t.Fatalf("over the balance: err = %v", err)
			}
			repo = waitingLeave(t, 5, "staff-user")
			if _, err := newLeaveTestService(repo).ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
				t.Fatal(err)
			}
			leave := stored(t, repo, "LeaveRequest", "lr1")
			payload, _ := leave["raw_payload"].(map[string]any)
			if leave["status"] != "approved" || payload["deduct_pay"] != false || payload["logic_applied"] != nil {
				t.Fatalf("approved leave = %v", leave)
			}
		})
	}
}

// approvalRuleExecutor is the company's own approval.route rule.
type approvalRuleExecutor struct {
	runner.Executor
	names  []string
	output map[string]any
}

func (e approvalRuleExecutor) OwnTexts(context.Context, string) ([]string, error) {
	return e.names, nil
}

func (e approvalRuleExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: e.output, Trace: map[string]any{"source": "company", "revision": 2}}, nil
}

// The company's own approval rule comes before the chain HR builds itself.
func TestTheCompanysApprovalRuleDecidesWhoSeesLeave(t *testing.T) {
	approvalchain.SetRule(route.CompanyRule{})
	for name, tc := range map[string]struct {
		rule   approvalRuleExecutor
		status string
		chain  string
	}{
		"names an approver":       {approvalRuleExecutor{names: []string{"leave_request"}, output: map[string]any{"primary_approver_role": "supervisor"}}, "pending", approvalchain.RuleRouteID},
		"asks nobody":             {approvalRuleExecutor{names: []string{"leave_request"}, output: map[string]any{"auto_approve": true}}, "approved", ""},
		"does not speak of leave": {approvalRuleExecutor{names: []string{"purchase_order"}, output: map[string]any{"auto_approve": true}}, "pending", defaultLeaveChainID},
	} {
		t.Run(name, func(t *testing.T) {
			runner.Register(tc.rule)
			t.Cleanup(func() { runner.Register(nil) })
			ctx := testutil.AdminContext(t)
			repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
			repo.Seed("LeaveType", map[string]any{"id": "unpaid", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Unpaid", "is_paid": false})
			svc := newLeaveTestService(repo)
			ask := func(leaveType string, start, end time.Time) *types.LeaveRequestResponse {
				t.Helper()
				got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: leaveType, StartDate: start, EndDate: end})
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			got := ask("annual", day(2030, 3, 3), day(2030, 3, 5))
			leave := stored(t, repo, "LeaveRequest", got.ID)
			if got.Status != tc.status || leave["status"] != tc.status {
				t.Fatalf("answered %q, stored %v, want %s", got.Status, leave, tc.status)
			}
			requests, _ := crud.NewCRUDPort(repo).ListData(ctx, approvalchain.RequestEntity, map[string]any{"entity_id": got.ID}, 5, 0)
			if tc.chain == "" {
				if len(requests) != 0 || leave["approved_by"] != leaveRuleApprover {
					t.Fatalf("approval requests = %v, approved by %v", requests, leave["approved_by"])
				}
				if balances, _, _ := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 5, 0); len(balances) != 1 || balances[0]["used_days"] != 3.0 {
					t.Fatalf("balance = %v", balances)
				}
				// The leave keeps what decided on it, and unpaid leave stays unpaid.
				unpaid := stored(t, repo, "LeaveRequest", ask("unpaid", day(2030, 3, 10), day(2030, 3, 11)).ID)
				payload, _ := unpaid["raw_payload"].(map[string]any)
				if decided := logicinvoke.DecisionsFromPayload(payload); len(decided) != 1 || decided[0].Key != route.ApprovalRouteLogicKey || payload["deduct_pay"] != true {
					t.Fatalf("the leave keeps %v", payload)
				}
				return
			}
			if len(requests) != 1 || approvalchain.SnapshotOf(requests[0]).ID != tc.chain {
				t.Fatalf("approval requests = %v, want %s", requests, tc.chain)
			}
		})
	}
}
