package service

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// leavePolicyExecutor answers hr.leave.policy as a rule the company published,
// or as the built-in one when platform is set.
type leavePolicyExecutor struct {
	output   map[string]any
	decide   func(input map[string]any) map[string]any
	platform bool
	inputs   []map[string]any
}

func (e *leavePolicyExecutor) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != hrLeavePolicyLogicKey {
		return &runner.Result{}, nil
	}
	e.inputs = append(e.inputs, input)
	output, source := e.output, "company"
	if e.decide != nil {
		output = e.decide(input)
	}
	if e.platform {
		source = "platform"
	}
	return &runner.Result{Output: output, Trace: map[string]any{"source": source, "revision": 4}}, nil
}
func (*leavePolicyExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*leavePolicyExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (e *leavePolicyExecutor) Own(_ context.Context, key string) (bool, error) {
	return key == hrLeavePolicyLogicKey && !e.platform, nil
}

func leavePolicyRepo() *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true, "min_notice_days": 7.0})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	return repo
}

// The company's hr.leave.policy rule sees the request's facts and decides;
// a refusal names its reason, an allowed request stores the decision and
// whether its days deduct pay.
func TestCreateLeaveRequest_FollowsTheCompanyLeavePolicy(t *testing.T) {
	repo := leavePolicyRepo()
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	req := types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2027, 3, 7), EndDate: day(2027, 3, 9)}

	exec := &leavePolicyExecutor{output: map[string]any{"allowed": false, "reason": "short_notice"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	if _, err := svc.CreateLeaveRequest(ctx, req); err == nil || !strings.Contains(err.Error(), "notice") {
		t.Fatalf("refused request: err = %v", err)
	}
	in := exec.inputs[0]
	if in["leave_type"] != "Annual" || in["is_paid"] != true || in["requested_days"] != 3.0 || in["min_notice_days"] != 7 || in["balance_capped"] != true || in["balance_available"] != 21.0 {
		t.Fatalf("rule input = %+v", in)
	}
	if rows, _, _ := repo.List(ctx, "LeaveRequest", map[string]any{"employee_id": "e1"}, 10, 0); len(rows) != 0 {
		t.Fatalf("a refused request was booked: %v", rows)
	}

	exec.output = map[string]any{"allowed": true, "max_days": 2.0}
	if _, err := svc.CreateLeaveRequest(ctx, req); err == nil || !strings.Contains(err.Error(), "at most 2") {
		t.Fatalf("over the cap: err = %v", err)
	}

	exec.output = map[string]any{"allowed": true, "deduct_pay": true}
	created, err := svc.CreateLeaveRequest(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "LeaveRequest", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := row["raw_payload"].(map[string]any)
	if payload["deduct_pay"] != true {
		t.Fatalf("raw_payload = %v, want deduct_pay true", row["raw_payload"])
	}
	want := []logicinvoke.Decision{{Key: hrLeavePolicyLogicKey, Source: "company", Revision: 4, Outcome: "allowed"}}
	if got := logicinvoke.DecisionsFromPayload(row["raw_payload"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}
}

// Without a rule the built-in policy applies (notice unless HR books it, no
// more than the balance; see the leave rules tests), and paid leave records
// that it does not deduct pay.
func TestCreateLeaveRequest_BuiltInPolicyWhenNoRuleRuns(t *testing.T) {
	repo := leavePolicyRepo()
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	runner.Register(nil)
	if _, err := svc.PreviewLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2027, 3, 7), EndDate: day(2027, 4, 15)}); err == nil || !strings.Contains(err.Error(), "insufficient leave balance") {
		t.Fatalf("over the balance: err = %v", err)
	}
	created, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2027, 3, 7), EndDate: day(2027, 3, 9)})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := repo.Get(ctx, "LeaveRequest", created.ID)
	if payload, _ := row["raw_payload"].(map[string]any); payload["deduct_pay"] != false || payload["logic_applied"] != nil {
		t.Fatalf("raw_payload = %v, want deduct_pay false and no decisions", row["raw_payload"])
	}
}

// Approval draws each calendar year's days from that year's balance. The
// built-in policy refuses a request over New Year that one year cannot cover,
// although both years together could; a rule of the company's own is asked about
// that year.
func TestCreateLeaveRequest_EachYearCoversItsOwnDays(t *testing.T) {
	withinBalance := func(in map[string]any) map[string]any {
		if in["requested_days"].(float64) > in["balance_available"].(float64) {
			return map[string]any{"allowed": false, "reason": "over_balance"}
		}
		return map[string]any{"allowed": true, "deduct_pay": false}
	}
	unpaidOverBalance := func(in map[string]any) map[string]any {
		return map[string]any{"allowed": true, "deduct_pay": in["requested_days"].(float64) > in["balance_available"].(float64)}
	}
	for name, tc := range map[string]struct {
		rule       leavePolicyExecutor
		refused    bool
		deductsPay bool
	}{
		"built-in":                     {rule: leavePolicyExecutor{platform: true, output: map[string]any{"allowed": true}}, refused: true},
		"a rule within the balance":    {rule: leavePolicyExecutor{decide: withinBalance}, refused: true},
		"a rule that allows it":        {rule: leavePolicyExecutor{output: map[string]any{"allowed": true}}},
		"a rule that allows it unpaid": {rule: leavePolicyExecutor{decide: unpaidOverBalance}, deductsPay: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := leavePolicyRepo()
			for year, left := range map[int]float64{2026: 0, 2027: 21} {
				repo.Seed("LeaveBalance", map[string]any{
					"id": "lb" + strconv.Itoa(year), "tenant_id": "tenant-test", "company_id": "company-test",
					"employee_id": "e1", "leave_type_id": "annual", "year": year, "balance": left, "used_days": 21 - left,
				})
			}
			svc := newLeaveTestService(repo)
			ctx := testutil.AdminContext(t)
			runner.Register(&tc.rule)
			t.Cleanup(func() { runner.Register(nil) })
			req := types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 12, 28), EndDate: day(2027, 1, 7)}
			_, previewErr := svc.PreviewLeaveRequest(ctx, req)
			created, err := svc.CreateLeaveRequest(ctx, req)
			if tc.refused {
				for _, err := range []error{previewErr, err} {
					if err == nil || !strings.Contains(err.Error(), "in 2026") {
						t.Fatalf("err = %v, want the 2026 balance to refuse it", err)
					}
				}
				return
			}
			if previewErr != nil || err != nil {
				t.Fatalf("the rule allows it: %v, %v", previewErr, err)
			}
			row, _ := repo.Get(ctx, "LeaveRequest", created.ID)
			if payload, _ := row["raw_payload"].(map[string]any); payload["deduct_pay"] != tc.deductsPay {
				t.Fatalf("raw_payload = %v, want deduct_pay %v", row["raw_payload"], tc.deductsPay)
			}
		})
	}
}
