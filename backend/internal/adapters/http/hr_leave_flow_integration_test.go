//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	hrtypes "github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestHRLeaveLifecycleIntegration runs leave request → approve → cancel on the
// real schema: the reviewer is a user (not an employee), approval draws the
// working days (Fri/Sat weekend, company holiday excluded) from a balance
// provisioned from the leave type, and cancelling returns exactly those days.
func TestHRLeaveLifecycleIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1001"
		empID     = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1002"
		typeID    = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1003"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Leave Flow Co")
	cleanup := func() {
		c := context.Background()
		for _, q := range []string{
			`DELETE FROM approval_workflows WHERE company_id = $1`,
			`DELETE FROM leave_balances WHERE company_id = $1`,
			`DELETE FROM leave_requests WHERE company_id = $1`,
			`DELETE FROM company_holidays WHERE company_id = $1`,
			`DELETE FROM leave_types WHERE company_id = $1`,
			`DELETE FROM employees WHERE company_id = $1`,
		} {
			_, _ = db.Exec(c, q, companyID)
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// A Sunday-to-Thursday week two years out, with Tuesday a public holiday:
	// Sun..Thu is 5 calendar working days less the holiday = 4 leave days.
	year := time.Now().Year() + 2
	start := time.Date(year, 3, 1, 0, 0, 0, 0, time.UTC)
	for start.Weekday() != time.Sunday {
		start = start.AddDate(0, 0, 1)
	}
	end := start.AddDate(0, 0, 4)
	mustExec(`UPDATE companies SET settings = COALESCE(settings, '{}'::jsonb) - 'weekend_days' WHERE id = $1`, companyID)
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status) VALUES ($1, $2, $3, 'Leave Taker', 'active')`, empID, tenantID, companyID)
	mustExec(`INSERT INTO leave_types (id, tenant_id, company_id, name, days_per_year, is_paid) VALUES ($1, $2, $3, 'Annual', 21, true)`, typeID, tenantID, companyID)
	mustExec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date) VALUES ('5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1004', $1, $2, 'Holiday', $3::date)`,
		tenantID, companyID, start.AddDate(0, 0, 2).Format("2006-01-02"))

	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := hrservice.NewService(deps)
	const hrReviewerID = "00000000-0000-4000-8000-000000000801"
	hrCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: hrReviewerID, Role: "tenant_admin"})

	created, err := svc.CreateLeaveRequest(hrCtx, hrtypes.CreateLeaveRequest{EmployeeID: empID, LeaveTypeID: typeID, StartDate: start, EndDate: end, Reason: "trip"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Days != 4 {
		t.Fatalf("created days = %v, want 4", created.Days)
	}
	if _, err := svc.CreateLeaveRequest(hrCtx, hrtypes.CreateLeaveRequest{EmployeeID: empID, LeaveTypeID: typeID, StartDate: end, EndDate: end}); err == nil {
		t.Fatal("an overlapping leave request was accepted")
	}

	// The database refuses the overlap too (a writer that skips the service).
	if _, err := db.Exec(ctx, `INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status)
		VALUES ('5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1009', $1, $2, $3, $4, $5::date, $5::date, 'pending')`,
		tenantID, companyID, empID, typeID, end.Format("2006-01-02")); err == nil || !strings.Contains(err.Error(), "leave_requests_employee_no_overlap") {
		t.Fatalf("overlapping leave row: err = %v", err)
	}

	// Every request waits for its approval chain (the default one: the
	// company admins, as the employee has no manager); a direct decision is
	// refused and the chain's last decision approves it.
	if _, err := svc.ApproveLeaveRequest(hrCtx, hrtypes.ApproveLeaveRequest{ID: created.ID}); !apperr.IsConflict(err) {
		t.Fatalf("approving around the approval chain: err = %v", err)
	}
	closed := map[string]any{"entity_type": approvalchain.RecordLeaveRequest, "entity_id": created.ID}
	if err := approvalchain.ApplyOutcome(hrCtx, closed, approvalchain.StatusApproved); err != nil {
		t.Fatalf("approve: %v", err)
	}
	var approvedStatus, reviewer string
	if err := db.QueryRow(ctx, `SELECT status, approved_by FROM leave_requests WHERE id = $1`, created.ID).Scan(&approvedStatus, &reviewer); err != nil || approvedStatus != "approved" || reviewer != hrReviewerID {
		t.Fatalf("approved = %s by %s (%v)", approvedStatus, reviewer, err)
	}
	if err := approvalchain.ApplyOutcome(hrCtx, closed, approvalchain.StatusApproved); err == nil {
		t.Fatal("approved twice")
	}
	balance := func() (bal, used float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT balance, used_days FROM leave_balances WHERE employee_id = $1 AND leave_type_id = $2 AND year = $3`,
			empID, typeID, year).Scan(&bal, &used); err != nil {
			t.Fatalf("balance: %v", err)
		}
		return
	}
	if bal, used := balance(); bal != 17 || used != 4 {
		t.Fatalf("after approval balance=%v used=%v, want 17/4", bal, used)
	}

	// A holiday added after approval must not change what cancelling returns.
	mustExec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date) VALUES ('5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1005', $1, $2, 'Late holiday', $3::date)`,
		tenantID, companyID, start.Format("2006-01-02"))
	if _, err := svc.CancelLeaveRequest(hrCtx, hrtypes.CancelLeaveRequest{ID: created.ID}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if bal, used := balance(); bal != 21 || used != 0 {
		t.Fatalf("after cancel balance=%v used=%v, want 21/0", bal, used)
	}
	if _, err := svc.CancelLeaveRequest(hrCtx, hrtypes.CancelLeaveRequest{ID: created.ID}); err == nil {
		t.Fatal("cancelled twice")
	}
	if bal, _ := balance(); bal != 21 {
		t.Fatalf("second cancel changed the balance to %v", bal)
	}

	// A pending request is withdrawn without touching the balance.
	monday := start.AddDate(0, 0, 1)
	pending, err := svc.CreateLeaveRequest(hrCtx, hrtypes.CreateLeaveRequest{EmployeeID: empID, LeaveTypeID: typeID, StartDate: monday, EndDate: monday})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := svc.CancelLeaveRequest(hrCtx, hrtypes.CancelLeaveRequest{ID: pending.ID}); err != nil {
		t.Fatalf("withdraw pending: %v", err)
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM leave_requests WHERE id = $1`, pending.ID).Scan(&status); err != nil || status != "cancelled" {
		t.Fatalf("withdrawn status=%q err=%v", status, err)
	}
}

// TestHRAttendanceClockIntegration clocks an employee in and out through the
// self-service functions on the real schema and reads the day back.
func TestHRAttendanceClockIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d2001"
		empID     = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d2002"
		userID    = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d2003"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Clock Flow Co")
	cleanup := func() {
		c := context.Background()
		for _, q := range []string{
			`DELETE FROM timesheet_entries WHERE company_id = $1`,
			`DELETE FROM timesheets WHERE company_id = $1`,
			`DELETE FROM attendance WHERE company_id = $1`,
			`DELETE FROM employees WHERE company_id = $1`,
		} {
			_, _ = db.Exec(c, q, companyID)
		}
		_, _ = db.Exec(c, `DELETE FROM workspace_members WHERE id = $1`, userID)
	}
	cleanup()
	t.Cleanup(cleanup)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, 'clock-flow@example.test', 'x')`, userID, tenantID)
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, user_id) VALUES ($1, $2, $3, 'Clocker', 'active', $4)`, empID, tenantID, companyID, userID)

	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := hrservice.NewService(deps)
	me := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "staff"})

	in, err := svc.ClockAttendance(me, hrtypes.ClockAttendanceRequest{Action: "in"})
	if err != nil {
		t.Fatalf("clock in: %v", err)
	}
	if in.ClockIn == nil || in.ClockOut != nil {
		t.Fatalf("clock in = %+v", in)
	}
	if _, err := svc.ClockAttendance(me, hrtypes.ClockAttendanceRequest{Action: "in"}); err == nil {
		t.Fatal("clocked in twice the same day")
	}
	mine, err := svc.GetMyAttendance(me, hrtypes.MyAttendanceRequest{})
	if err != nil || !mine.ClockedIn {
		t.Fatalf("my attendance = %+v err %v", mine, err)
	}
	// Backdate the clock-in so clocking out closes a real span.
	mustExec(`UPDATE attendance SET clock_in = clock_in - interval '2 hours' WHERE employee_id = $1`, empID)
	out, err := svc.ClockAttendance(me, hrtypes.ClockAttendanceRequest{Action: "out"})
	if err != nil {
		t.Fatalf("clock out: %v", err)
	}
	if out.ClockOut == nil {
		t.Fatalf("clock out = %+v", out)
	}
	if _, err := svc.ClockAttendance(me, hrtypes.ClockAttendanceRequest{Action: "out"}); err == nil {
		t.Fatal("clocked out without being clocked in")
	}
	var hours float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(hours), 0) FROM timesheet_entries WHERE employee_id = $1 AND status = 'active'`, empID).Scan(&hours); err != nil {
		t.Fatal(err)
	}
	if hours < 1.9 || hours > 2.1 {
		t.Fatalf("timesheet hours = %v, want ~2", hours)
	}
	// One employee never holds overlapping live timesheets.
	if _, err := db.Exec(ctx, `INSERT INTO timesheets (id, tenant_id, company_id, name, employee_id, period_start, period_end, status)
		VALUES ('5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d2009', $1, $2, 'Overlap', $3, CURRENT_DATE - 1, CURRENT_DATE + 1, 'draft')`,
		tenantID, companyID, empID); err == nil || !strings.Contains(err.Error(), "timesheets_employee_no_overlap") {
		t.Fatalf("overlapping timesheet: err = %v", err)
	}
	var days int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM attendance WHERE employee_id = $1`, empID).Scan(&days); err != nil || days != 1 {
		t.Fatalf("attendance rows = %d err %v, want one for the day", days, err)
	}
}
