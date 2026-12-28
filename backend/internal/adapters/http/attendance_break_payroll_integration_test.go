//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/modules/payroll"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAttendanceBreakThroughHourlyPayrollHTTP(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID, employeeID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Attendance Tenant", "Attendance Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"payslips", "timesheet_entries", "timesheets", "payroll_runs", "attendance", "employees", "workspace_members", "payroll_tax_brackets", "tax_zones", "entity_revisions", "event_outbox", "audit_logs"} {
			_, err := db.Exec(bg, "DELETE FROM "+table+" WHERE tenant_id=$1", tenantID)
			if err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
		_, err := db.Exec(bg, "DELETE FROM companies WHERE id=$1", companyID)
		require.NoError(t, err)
		_, err = db.Exec(bg, "DELETE FROM tenants WHERE id=$1", tenantID)
		require.NoError(t, err)
	})
	_, err := db.Exec(ctx, `INSERT INTO workspace_members (id,tenant_id,email,password_hash,full_name,status)
	 VALUES ($1,$2,$3,'x','Hourly employee','active')`, userID, tenantID, userID+"@example.test")
	require.NoError(t, err)
	_, err = db.Exec(ctx, `INSERT INTO employees (id,tenant_id,company_id,user_id,full_name,employment_status,salary_type,hourly_rate,hire_date)
	 VALUES ($1,$2,$3,$4,'Hourly employee','active','hourly',20,'2026-01-01')`, employeeID, tenantID, companyID, userID)
	require.NoError(t, err)

	_, err = db.Exec(ctx, `INSERT INTO payroll_tax_brackets (id,tenant_id,company_id,name,rate,sort_order)
		VALUES ($1,$2,$3,'No income tax',0,0)`, uuid.NewString(), tenantID, companyID)
	require.NoError(t, err)

	clock := &pluginkit.FixedClock{}
	repo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(repo)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Clock: clock, Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db),
	})
	priorCRUD := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(priorCRUD) })
	registry := functions.NewRegistry()
	people := hrservice.NewService(deps)
	deps.Registry.Register(plugincaps.CapHRCalendar, people.(plugincaps.HRCalendarPort))
	hrservice.RegisterFunctions(registry, people)
	sheets := timesheetsservice.New(deps)
	sheetConfig := crud.EntityConfigFor("Timesheet", "timesheets")
	sheets.TimesheetConfig()(&sheetConfig)
	crud.RegisterConfiguredEntity(sheetConfig, deps)
	timesheetsservice.RegisterFunctions(registry, sheets)
	payrollservice.RegisterFunctions(registry, payrollservice.New(deps), payroll.NewPayrollRunPort(deps))
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repo, Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	require.NoError(t, err)
	employee := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, userID, "employee")(handler.Routes())
	manager := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, uuid.NewString(), "manager")(handler.Routes())
	invoke := func(routes http.Handler, name string, data map[string]any) map[string]any {
		t.Helper()
		return decodeFunctionData(t, doFunctionPostIT(t, routes, "/"+name, data), name)
	}
	punch := func(hour int, action string) string {
		t.Helper()
		clock.Fixed = time.Date(2026, 6, 9, hour, 0, 0, 0, time.UTC)
		entry := invoke(employee, "clockAttendance", map[string]any{"action": action})
		id, ok := entry["id"].(string)
		require.True(t, ok)
		state := invoke(employee, "getMyAttendance", map[string]any{})
		require.Equal(t, action == "in", state["clocked_in"])
		require.Equal(t, id, state["attendance"].(map[string]any)["id"])
		return id
	}
	morning := punch(9, "in")
	require.Equal(t, morning, punch(12, "out"))
	afternoon := punch(13, "in")
	require.NotEqual(t, morning, afternoon)
	require.Equal(t, http.StatusConflict, doFunctionPostIT(t, employee, "/clockAttendance", map[string]any{"action": "in"}).Code)
	require.Equal(t, afternoon, punch(17, "out"))
	assertFlowHTTPFailure(t, doFunctionPostIT(t, employee, "/clockAttendance", map[string]any{"action": "out"}), "repeat clock-out")

	var timesheetID string
	var entries, hours int
	err = db.QueryRow(ctx, `SELECT min(e.timesheet_id), count(*), sum(e.hours)
		FROM timesheet_entries e JOIN attendance a ON a.id=e.attendance_id
		WHERE e.employee_id=$1 AND e.status='active' AND e.source='attendance'
		AND e.clock_in=a.clock_in AND e.clock_out=a.clock_out`, employeeID).Scan(&timesheetID, &entries, &hours)
	require.NoError(t, err)
	require.Equal(t, 2, entries)
	require.Equal(t, 7, hours)
	invoke(employee, "submitTimesheet", map[string]any{"id": timesheetID})
	invoke(manager, "approveTimesheet", map[string]any{"id": timesheetID})
	run := invoke(manager, "processPayroll", map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	require.Equal(t, "calculated", run["status"])
	var base float64
	require.NoError(t, db.QueryRow(ctx, `SELECT base_salary FROM payslips WHERE employee_id=$1 AND payroll_run_id=$2`, employeeID, run["payroll_run_id"]).Scan(&base))
	require.Equal(t, float64(140), base)
}
