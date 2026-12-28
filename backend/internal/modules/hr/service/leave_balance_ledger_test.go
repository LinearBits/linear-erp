package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func balanceOf(t *testing.T, repo *testutil.MockEntityRepository, ctx context.Context) (balance, used float64, rows int) {
	t.Helper()
	list, _, err := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		return 0, 0, 0
	}
	return list[0]["balance"].(float64), list[0]["used_days"].(float64), len(list)
}

// Approval draws each working day once and records it; cancelling returns
// exactly that, even when the calendar changed in between.
func TestLeaveBalance_ApproveOnceCancelReturnsWhatWasDrawn(t *testing.T) {
	ctx := testutil.AdminContext(t)
	// Sun 3 – Tue 5 March 2030: three working days in a Fri/Sat week.
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
	svc := newLeaveTestService(repo)

	got, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Days != 3 {
		t.Fatalf("days = %v, want 3", got.Days)
	}
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("approved twice")
	}
	if bal, used, n := balanceOf(t, repo, ctx); n != 1 || bal != 18 || used != 3 {
		t.Fatalf("after approval balance=%v used=%v rows=%d", bal, used, n)
	}

	repo.Seed("CompanyHoliday", map[string]any{"id": "h", "tenant_id": "tenant-test", "company_id": "company-test", "holiday_date": day(2030, 3, 4)})
	if _, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	if bal, used, _ := balanceOf(t, repo, ctx); bal != 21 || used != 0 {
		t.Fatalf("after cancel balance=%v used=%v, want 21/0", bal, used)
	}
	if _, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("cancelled twice")
	}
	if bal, _, _ := balanceOf(t, repo, ctx); bal != 21 {
		t.Fatalf("second cancel moved the balance to %v", bal)
	}
}

func TestLeaveBalance_Rules(t *testing.T) {
	ctx := testutil.AdminContext(t)
	cases := []struct {
		name        string
		leaveType   map[string]any
		balance     map[string]any
		wantErr     bool
		wantBalance float64
		wantRows    int
	}{
		{name: "paid leave provisions the allowance", leaveType: map[string]any{"days_per_year": 21.0, "is_paid": true}, wantBalance: 18, wantRows: 1},
		{name: "unpaid leave without a balance is uncapped and draws nothing", leaveType: map[string]any{"days_per_year": 0.0, "is_paid": false}, wantRows: 0},
		{name: "insufficient balance is refused", leaveType: map[string]any{"days_per_year": 21.0, "is_paid": true},
			balance: map[string]any{"balance": 2.0, "used_days": 19.0}, wantErr: true, wantBalance: 2, wantRows: 1},
		{name: "paid type with no allowance is refused", leaveType: map[string]any{"days_per_year": 0.0, "is_paid": true}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
			lt := map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Leave"}
			for k, v := range tc.leaveType {
				lt[k] = v
			}
			repo.Seed("LeaveType", lt)
			if tc.balance != nil {
				row := map[string]any{"id": "lb", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "leave_type_id": "annual", "year": 2030}
				for k, v := range tc.balance {
					row[k] = v
				}
				repo.Seed("LeaveBalance", row)
			}
			_, err := newLeaveTestService(repo).ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && !apperr.IsBadRequest(err) {
				t.Fatalf("err = %v, want a validation error", err)
			}
			bal, _, n := balanceOf(t, repo, ctx)
			if n != tc.wantRows || (n > 0 && bal != tc.wantBalance) {
				t.Fatalf("balance=%v rows=%d, want %v/%d", bal, n, tc.wantBalance, tc.wantRows)
			}
			stored, _ := repo.Get(ctx, "LeaveRequest", "lr1")
			wantStatus := "approved"
			if tc.wantErr {
				wantStatus = "pending"
			}
			if stored["status"] != wantStatus {
				t.Fatalf("status = %v, want %s", stored["status"], wantStatus)
			}
		})
	}
}

func TestParseDeductedDays(t *testing.T) {
	cases := []struct {
		name string
		raw  any
		want map[int]float64
		ok   bool
	}{
		{"nil", nil, map[int]float64{}, true},
		{"map", map[string]any{"2030": 3.0, "2031": "1"}, map[int]float64{2030: 3, 2031: 1}, true},
		{"json text", `{"2030": 2.5}`, map[int]float64{2030: 2.5}, true},
		{"json bytes", []byte(`{}`), map[int]float64{}, true},
		{"bad year", map[string]any{"next": 1.0}, nil, false},
		{"bad json", "{", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseDeductedDays(tc.raw)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v", err)
			}
			if tc.ok && len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for y, d := range tc.want {
				if got[y] != d {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestCreateLeaveRequest_ComputesDaysAndRefusesOverlap(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 5))
	svc := newLeaveTestService(repo)
	// Client-sent days do not exist on the request; the server counts them.
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 6), EndDate: day(2030, 3, 10)})
	if err != nil {
		t.Fatal(err)
	}
	// Wed 6 – Sun 10: Friday and Saturday are the weekend.
	if got.Days != 3 {
		t.Fatalf("days = %v, want 3", got.Days)
	}
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 5), EndDate: day(2030, 3, 5)}); err == nil || !apperr.IsConflict(err) {
		t.Fatalf("overlap with approved leave: err = %v", err)
	}
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 8), EndDate: day(2030, 3, 9)}); err == nil {
		t.Fatal("a weekend-only request was accepted")
	}
}

// A request needing more days than the year's balance (or, with no balance
// row yet, the leave type's allowance) is refused when made, not at approval.
func TestCreateLeaveRequest_RefusesOverBalance(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 5))
	repo.Seed("LeaveType", map[string]any{"id": "short", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Short", "days_per_year": 2.0, "is_paid": true, "is_active": true})
	svc := newLeaveTestService(repo)
	// Sun 7 – Tue 9 April 2030: three working days against a two-day allowance.
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "short", StartDate: day(2030, 4, 7), EndDate: day(2030, 4, 9)}); err == nil {
		t.Fatal("a request over the allowance was accepted")
	}
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "short", StartDate: day(2030, 4, 7), EndDate: day(2030, 4, 8)}); err != nil {
		t.Fatalf("a request within the allowance: %v", err)
	}
}

func TestCreateLeaveRequest_RefusesInactiveLeaveType(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 5))
	repo.Seed("LeaveType", map[string]any{"id": "retired", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Retired", "days_per_year": 5.0, "is_paid": true, "is_active": false})
	svc := newLeaveTestService(repo)
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "retired", StartDate: day(2030, 4, 1), EndDate: day(2030, 4, 1)}); err == nil {
		t.Fatal("leave was requested on an inactive leave type")
	}
}

// HR adjusts a balance with a reason; the adjustment is recorded and the
// balance never goes below zero.
func TestAdjustLeaveBalance(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
	svc := newLeaveTestService(repo)
	req := types.AdjustLeaveBalanceRequest{EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: 2.5, Reason: "Carried over from 2029"}

	lockErr := errors.New("employee leave lock interrupted")
	tx := interruptedLeaveBalanceTx{t: t, err: lockErr}
	if _, err := svc.AdjustLeaveBalance(db.ContextWithTx(ctx, tx), req); !errors.Is(err, lockErr) {
		t.Fatalf("adjustment when the employee leave lock fails: %v, want %v", err, lockErr)
	}
	if _, _, n := balanceOf(t, repo, ctx); n != 0 {
		t.Fatal("an interrupted lock must not provision a balance")
	}

	told := recordAnnouncements(t)
	got, err := svc.AdjustLeaveBalance(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	// No balance yet: it starts from the 21-day allowance.
	if got.Balance != 23.5 {
		t.Fatalf("balance = %v, want 23.5", got.Balance)
	}
	told.want(t, "LeaveBalanceAdjustment", "created")
	if row := told.want(t, "LeaveBalance", "created"); row["balance"] != 23.5 {
		t.Fatalf("the workflows read a balance of %v", row["balance"])
	}
	if bal, used, n := balanceOf(t, repo, ctx); n != 1 || bal != 23.5 || used != 0 {
		t.Fatalf("stored balance=%v used=%v rows=%d", bal, used, n)
	}
	adjustments, _, err := repo.List(ctx, "LeaveBalanceAdjustment", map[string]any{"leave_balance_id": got.LeaveBalanceID}, 10, 0)
	if err != nil || len(adjustments) != 1 || adjustments[0]["days"] != 2.5 || adjustments[0]["balance_after"] != 23.5 || adjustments[0]["reason"] != "Carried over from 2029" {
		t.Fatalf("adjustments = %v (%v)", adjustments, err)
	}

	for name, bad := range map[string]types.AdjustLeaveBalanceRequest{
		"no reason":        {EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: 1},
		"zero days":        {EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Reason: "x"},
		"fractional cents": {EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: 0.125, Reason: "x"},
		"below zero":       {EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: -24, Reason: "x"},
	} {
		if _, err := svc.AdjustLeaveBalance(ctx, bad); apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("%s: err = %v, want a validation error", name, err)
		}
	}
	if bal, _, _ := balanceOf(t, repo, ctx); bal != 23.5 {
		t.Fatalf("refused adjustments moved the balance to %v", bal)
	}
}

// HR does not adjust its own balance, by the session's employee or by the
// account linked to the employee record: like its own leave, another HR
// member decides it.
func TestAdjustLeaveBalance_RefusesOwnBalance(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
	svc := newLeaveTestService(repo)
	req := types.AdjustLeaveBalanceRequest{EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: 5, Reason: "bonus days"}
	for name, scope := range map[string]tenant.Scope{
		"linked account":   {TenantID: "tenant-test", CompanyID: "company-test", UserID: "staff-user", Role: "admin", BaseRoleType: "tenant_admin"},
		"session employee": {TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", EmployeeID: "e1", Role: "admin", BaseRoleType: "tenant_admin"},
	} {
		if _, err := svc.AdjustLeaveBalance(tenant.WithScope(context.Background(), scope), req); !apperr.IsForbidden(err) {
			t.Fatalf("%s: err = %v, want forbidden", name, err)
		}
	}
	if _, _, n := balanceOf(t, repo, testutil.AdminContext(t)); n != 0 {
		t.Fatal("a refused self-adjustment provisioned a balance")
	}
	if _, err := svc.AdjustLeaveBalance(testutil.AdminContext(t), req); err != nil {
		t.Fatalf("another HR member's adjustment: %v", err)
	}
}

type interruptedLeaveBalanceTx struct {
	testTx
	t   *testing.T
	err error
}

func (tx interruptedLeaveBalanceTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	tx.t.Helper()
	if len(args) != 1 || args[0] != "leave_request:e1" {
		tx.t.Fatalf("adjustment acquired lock with %v, want the employee's shared leave lock", args)
	}
	return pgconn.CommandTag{}, tx.err
}

// Next year's balance row carries over this year's unused days as they stood
// when it was created; later use, returns and adjustments in this year move it.
func TestLeaveCarryOver_FollowsLaterChangesToThePreviousYear(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2031, 3, 3), day(2031, 3, 3))
	if _, err := repo.Update(ctx, "LeaveType", "annual", map[string]any{"carry_over_max_days": 5.0}); err != nil {
		t.Fatal(err)
	}
	seedBalance := func(id string, year int, balance, used float64) {
		repo.Seed("LeaveBalance", map[string]any{
			"id": id, "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
			"leave_type_id": "annual", "year": year, "balance": balance, "used_days": used,
		})
	}
	seedBalance("y2030", 2030, 10, 11)
	seedBalance("y2031", 2031, 24, 2) // 21 + 5 carried - 2 used
	seedBalance("y2032", 2032, 26, 0) // 21 + 5 carried
	svc := newLeaveTestService(repo).(*DefaultService)
	balance := func(id string) float64 {
		t.Helper()
		row, err := repo.Get(ctx, "LeaveBalance", id)
		if err != nil {
			t.Fatal(err)
		}
		return row["balance"].(float64)
	}
	check := func(step string, want2030, want2031, want2032 float64) {
		t.Helper()
		if got := []float64{balance("y2030"), balance("y2031"), balance("y2032")}; got[0] != want2030 || got[1] != want2031 || got[2] != want2032 {
			t.Fatalf("%s: balances = %v, want [%v %v %v]", step, got, want2030, want2031, want2032)
		}
	}

	if _, err := svc.drawLeaveBalance(ctx, "e1", "annual", 4, 2030, day(2030, 12, 31), false); err != nil {
		t.Fatal(err)
	}
	check("draw within the cap", 6, 24, 26)
	if _, err := svc.drawLeaveBalance(ctx, "e1", "annual", 4, 2030, day(2030, 12, 31), false); err != nil {
		t.Fatal(err)
	}
	check("draw into the carry-over", 2, 21, 26)
	if err := svc.returnLeaveBalance(ctx, "e1", "annual", 4, 2030); err != nil {
		t.Fatal(err)
	}
	check("return", 6, 24, 26)
	if _, err := svc.AdjustLeaveBalance(ctx, types.AdjustLeaveBalanceRequest{EmployeeID: "e1", LeaveTypeID: "annual", Year: 2030, Days: -6, Reason: "correction"}); err != nil {
		t.Fatal(err)
	}
	check("adjustment", 0, 19, 26)
	if _, err := svc.AdjustLeaveBalance(ctx, types.AdjustLeaveBalanceRequest{EmployeeID: "e1", LeaveTypeID: "annual", Year: 2031, Days: -16, Reason: "correction"}); err != nil {
		t.Fatal(err)
	}
	check("cascade into the year after", 0, 3, 24)
}
