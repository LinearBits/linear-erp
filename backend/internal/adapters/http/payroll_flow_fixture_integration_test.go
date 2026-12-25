//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/modules/payroll"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// payrollFlow is a company with a chart of accounts, no income tax and the
// people suite's functions over HTTP, on the real schema and real postings.
type payrollFlow struct {
	t                   *testing.T
	db                  *pgxpool.Pool
	ctx                 context.Context
	tenantID, companyID string
	clock               *pluginkit.FixedClock
	fns, entities       http.Handler
	deps                pluginkit.ServiceDeps
	people              hrservice.Service
}

// flow users: who runs payroll, who approves it, and an employee.
const (
	flowRunner   = "00000000-0000-4000-8000-000000000101"
	flowApprover = "00000000-0000-4000-8000-000000000102"
)

func newPayrollFlow(t *testing.T) *payrollFlow {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := testutil.OpenIntegrationPool(t, ctx)
	f := &payrollFlow{t: t, db: db, ctx: ctx, tenantID: uuid.NewString(), companyID: uuid.NewString(), clock: &pluginkit.FixedClock{Fixed: time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)}}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, f.tenantID, f.companyID, "Payroll Flow Tenant", "Payroll Flow Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{
			"final_settlement_lines", "final_settlements", "leave_balance_adjustments", "leave_balances", "employee_loan_entries", "employee_loans", "payroll_payments", "payroll_pay_items", "payroll_remittances", "payroll_liabilities", "payroll_leave_days", "payroll_paid_days", "system_settings", "entity_revisions", "transaction_ledgers", "journals",
			"payslip_lines", "timesheet_entries", "timesheets", "attendance", "shifts", "schedules", "payslips", "payroll_runs", "leave_requests", "leave_types",
			"employee_salary_components", "salary_components", "company_holidays", "payroll_tax_brackets", "employees", "workspace_members",
			"posting_accounts", "chart_of_accounts", "event_outbox", "audit_logs",
		} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, f.companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, f.tenantID)
	})
	f.exec(`INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, rate, sort_order) VALUES ($1, $2, $3, 'No income tax', 0, 0)`,
		uuid.NewString(), f.tenantID, f.companyID)

	repo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(repo)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Clock: f.clock, Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), Outbox: outbox.NewPostgresOutbox(db),
	})
	prior := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prior) })
	fin := financeservice.NewService(deps, finrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, port))
	people := hrservice.NewService(deps)
	deps.Registry.Register(plugincaps.CapHRCalendar, people.(plugincaps.HRCalendarPort))
	deps.Registry.Register(plugincaps.CapHRAttendance, people.(plugincaps.HRAttendancePort))
	deps.Registry.Register(plugincaps.CapHRLeaving, people.(plugincaps.HRLeavingPort))
	f.deps, f.people = deps, people
	crud.Register("Employee", people.Employees())
	crud.Register("Attendance", people.Attendance())
	sheets := timesheetsservice.New(deps)
	pay := payrollservice.New(deps)
	for entity, cfg := range map[[2]string]entityplugin.EntityConfigMutator{
		{"Timesheet", "timesheets"}:                                                sheets.TimesheetConfig(),
		{payrolltypes.EntityPayrollPayItem, "payroll_pay_items"}:                   pay.PayItemConfig(),
		{payrolltypes.EntityEmployeeLoan, "employee_loans"}:                        pay.LoanConfig(),
		{payrolltypes.EntitySalaryComponent, "salary_components"}:                  pay.SalaryComponentConfig(),
		{payrolltypes.EntityEmployeeSalaryComponent, "employee_salary_components"}: pay.SalaryAssignmentConfig(),
	} {
		config := crud.EntityConfigFor(entity[0], entity[1])
		cfg(&config)
		crud.RegisterConfiguredEntity(config, deps)
	}
	registry := functions.NewRegistry()
	hrservice.RegisterFunctions(registry, people)
	timesheetsservice.RegisterFunctions(registry, sheets)
	payrollservice.RegisterFunctions(registry, pay, payroll.NewPayrollRunPort(deps))
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: registry, Authz: permissiveIntegrationAuthPort{}})
	require.NoError(t, err)
	f.fns = handler.Routes()
	f.entities = adaptershttp.NewEntityHandler(port, typedrepo.NewTxManager(db), nil, outbox.NewPostgresOutbox(db), testPlatformAuthPort{}).Routes()

	_, err = fin.SeedChartOfAccounts(tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: flowRunner, Role: "admin"}), financetypes.SeedChartOfAccountsRequest{})
	require.NoError(t, err)
	return f
}

// peopleSeenBy is the HR service behind another authorizer.
func (f *payrollFlow) peopleSeenBy(authz plugincaps.AuthorizationPort) hrservice.Service {
	f.t.Helper()
	deps := f.deps
	deps.Registry = pluginkit.NewServiceRegistry()
	deps.Registry.Register(plugincaps.CapAuthorization, authz)
	deps.Registry.Register(plugincaps.CapSystemLookup, plugincaps.NewCRUDSystemLookup(f.deps.CRUD))
	return hrservice.NewService(deps)
}

// requireTenantOnly checks the row level security of a table that holds rows of
// the flow's tenant: its own scope reads them, another tenant's reads none.
func (f *payrollFlow) requireTenantOnly(tables ...string) {
	f.t.Helper()
	pool := testutil.OpenIntegrationRLSDBPool(f.t, f.ctx)
	for _, table := range tables {
		for tenantID, own := range map[string]bool{f.tenantID: true, uuid.NewString(): false} {
			var n int
			scoped := tenant.WithScope(f.ctx, tenant.Scope{TenantID: tenantID, CompanyID: f.companyID, UserID: flowRunner, Role: "admin"})
			require.NoError(f.t, pool.QueryRow(scoped, `SELECT count(*) FROM `+table).Scan(&n), table)
			require.Equal(f.t, own, n > 0, "%s: %d rows for tenant %s (own: %v)", table, n, tenantID, own)
		}
	}
}

func (f *payrollFlow) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.db.Exec(f.ctx, q, args...)
	require.NoError(f.t, err, q)
}

// row reads one row as a map.
func (f *payrollFlow) row(q string, args ...any) map[string]any {
	f.t.Helper()
	var raw []byte
	require.NoError(f.t, f.db.QueryRow(f.ctx, `SELECT to_jsonb(r) FROM (`+q+`) r`, args...).Scan(&raw), q)
	out := map[string]any{}
	require.NoError(f.t, json.Unmarshal(raw, &out))
	return out
}

func (f *payrollFlow) count(q string, args ...any) int {
	f.t.Helper()
	var n int
	require.NoError(f.t, f.db.QueryRow(f.ctx, q, args...).Scan(&n), q)
	return n
}

// serve sends a request as a user of a company.
func (f *payrollFlow) serve(h http.Handler, tenantID, companyID, user, method, path string, body any) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.serveAs("manager", h, tenantID, companyID, user, method, path, body)
}

// serveAs sends it with a role: the entity API lets a manager add records and
// an admin change them.
func (f *payrollFlow) serveAs(role string, h http.Handler, tenantID, companyID, user, method, path string, body any) *httptest.ResponseRecorder {
	f.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(f.t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: role}
	req = req.WithContext(platformhttp.WithClaimsForTest(tenant.WithScope(req.Context(), scope),
		&platformauth.Claims{UserID: user, TenantID: tenantID, Role: scope.Role}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func (f *payrollFlow) call(user, fn string, data map[string]any) map[string]any {
	f.t.Helper()
	return decodeFunctionData(f.t, f.serve(f.fns, f.tenantID, f.companyID, user, http.MethodPost, "/"+fn, data), fn)
}

// refused calls a function that must fail with the status, and returns the
// answer.
func (f *payrollFlow) refused(user, fn string, data map[string]any, status int) string {
	f.t.Helper()
	rec := f.serve(f.fns, f.tenantID, f.companyID, user, http.MethodPost, "/"+fn, data)
	require.Equal(f.t, status, rec.Code, "%s: %s", fn, rec.Body.String())
	return rec.Body.String()
}

// edit changes a record through the entity API and returns the status.
func (f *payrollFlow) edit(entity, id string, data map[string]any) int {
	f.t.Helper()
	rec := f.serveAs("admin", f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPut, "/"+entity+"/"+id, data)
	f.t.Logf("edit %s: %d %s", entity, rec.Code, rec.Body.String())
	return rec.Code
}

// create writes a record through the entity API and returns its id.
func (f *payrollFlow) create(user, entity string, data map[string]any) string {
	f.t.Helper()
	rec := f.serve(f.entities, f.tenantID, f.companyID, user, http.MethodPost, "/"+entity, data)
	require.Less(f.t, rec.Code, 300, "%s: %s", entity, rec.Body.String())
	var out map[string]any
	require.NoError(f.t, json.Unmarshal(rec.Body.Bytes(), &out))
	if inner, ok := out["data"].(map[string]any); ok {
		out = inner
	}
	id, _ := out["id"].(string)
	require.NotEmpty(f.t, id, rec.Body.String())
	return id
}

// employee adds an employee; extra columns override the defaults.
func (f *payrollFlow) employee(name string, extra map[string]any) string {
	f.t.Helper()
	id := uuid.NewString()
	row := map[string]any{"id": id, "tenant_id": f.tenantID, "company_id": f.companyID, "full_name": name, "employment_status": "active", "salary_type": "monthly", "hire_date": "2025-01-01"}
	for k, v := range extra {
		row[k] = v
	}
	raw, err := json.Marshal(row)
	require.NoError(f.t, err)
	cols := ""
	for k := range row {
		if cols != "" {
			cols += ", "
		}
		cols += k
	}
	f.exec(`INSERT INTO employees (`+cols+`) SELECT `+cols+` FROM jsonb_populate_record(NULL::employees, $1::jsonb)`, string(raw))
	return id
}

// run calculates payroll and returns the run.
func (f *payrollFlow) run(data map[string]any) map[string]any {
	f.t.Helper()
	out := f.call(flowRunner, "processPayroll", data)
	id, _ := out["payroll_run_id"].(string)
	stored := f.row(`SELECT * FROM payroll_runs WHERE id = $1`, id)
	require.Equal(f.t, "calculated", stored["status"], stored["notes"])
	return stored
}

func (f *payrollFlow) slip(runID, employeeID any) map[string]any {
	f.t.Helper()
	return f.row(`SELECT * FROM payslips WHERE payroll_run_id = $1 AND employee_id = $2`, runID, employeeID)
}

// journal is a posting's net amount per account code: debits less credits.
func (f *payrollFlow) journal(key string) map[string]float64 {
	f.t.Helper()
	rows, err := f.db.Query(f.ctx, `SELECT regexp_replace(a.account_code, '^.*-', ''), sum(l.debit - l.credit)::float8 FROM transaction_ledgers l
		JOIN journals j ON j.id = l.journal_id JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE j.company_id = $1 AND j.dedupe_key = $2 GROUP BY 1`, f.companyID, key)
	require.NoError(f.t, err)
	defer rows.Close()
	out := map[string]float64{}
	sum := 0.0
	for rows.Next() {
		var code string
		var net float64
		require.NoError(f.t, rows.Scan(&code, &net))
		out[code] = net
		sum += net
	}
	require.NoError(f.t, rows.Err())
	require.Less(f.t, math.Abs(sum), 0.005, "journal %s is not balanced: %v", key, out)
	return out
}
