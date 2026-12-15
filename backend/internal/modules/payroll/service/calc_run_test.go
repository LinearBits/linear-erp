package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type payrollTestOutbox struct{ events []events.Event }

func (o *payrollTestOutbox) Enqueue(_ context.Context, event events.Event) error {
	o.events = append(o.events, event)
	return nil
}

type interruptedPayrollCRUD struct {
	plugincaps.CRUDPort
	cancel context.CancelFunc
}

func (p interruptedPayrollCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Employee" {
		p.cancel()
		return nil, 0, ctx.Err()
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (p interruptedPayrollCRUD) Update(ctx context.Context, entity, id string, patch map[string]any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return p.CRUDPort.Update(ctx, entity, id, patch)
}

func TestProcessPayrollRequestCancellationPersistsFailure(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"}
	baseCtx := tenant.WithScope(context.Background(), scope)
	ctx, cancel := context.WithCancel(baseCtx)
	defer cancel()
	port := interruptedPayrollCRUD{CRUDPort: crud.NewCRUDPort(repo), cancel: cancel}
	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: port, TxMgr: testTxManager{}, Outbox: outbox,
	}))

	result, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{
		CompanyID: "c1", PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30",
	})
	if err != nil {
		t.Fatal(err)
	}
	run, payslips := finishTestPayroll(t, baseCtx, svc, repo, outbox, result.PayrollRunID)
	if result.Status != runError || run["status"] != runError || len(payslips) != 0 {
		t.Fatalf("run status = %v, response status = %v, payslips = %d", run["status"], result.Status, len(payslips))
	}
}

func finishTestPayroll(t *testing.T, ctx context.Context, svc *Service, repo *testutil.MockEntityRepository, outbox *payrollTestOutbox, runID string) (map[string]any, []map[string]any) {
	t.Helper()
	if runID == "" || len(outbox.events) == 0 || outbox.events[0].EntityID != runID || outbox.events[0].Type != events.PayrollRunCreated {
		t.Fatalf("expected payroll_run.created for %q first, got %#v", runID, outbox.events)
	}
	run, err := repo.Get(ctx, "PayrollRun", runID)
	if err != nil {
		t.Fatal(err)
	}
	// A calculated run announces it (workflows ask for its approval).
	calculated := 0
	for _, ev := range outbox.events {
		if ev.Type == events.PayrollRunCalculated && ev.EntityID == runID {
			calculated++
		}
	}
	if want := map[bool]int{true: 1, false: 0}[run["status"] == "calculated"]; calculated != want {
		t.Fatalf("payroll_run.calculated events = %d for a %v run, want %d", calculated, run["status"], want)
	}
	payslips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": runID}, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	return run, payslips
}

func TestProcessPayroll_createsRunAndPayslips(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(10).taxBrackets)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		switch entity {
		case "employee":
			return []map[string]any{
				{
					"id":                "e1",
					"full_name":         "Alice",
					"salary":            1000.0,
					"employment_status": "active",
					"company_id":        "c1",
				},
			}
		case "salarycomponent":
			return []map[string]any{
				{
					"id":               "sc1",
					"component_type":   "earning",
					"calculation_type": "fixed",
					"amount":           100.0,
					"is_taxable":       true,
					"is_active":        true,
				},
			}
		default:
			return items
		}
	}

	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	payload, err := json.Marshal(map[string]any{
		"company_id":   "c1",
		"period_start": "2026-06-01",
		"period_end":   "2026-06-30",
		"pay_date":     "2026-06-30",
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := reg.Dispatch(ctx, "processPayroll", json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	res := out.(*types.ProcessPayrollResponse)
	run, payslips := finishTestPayroll(t, ctx, svc, repo, outbox, res.PayrollRunID)
	if run["status"] != "calculated" || run["employee_count"] != 1 || len(payslips) != 1 {
		t.Fatalf("unexpected payroll result: %#v, %#v", run, payslips)
	}
	if run["total_gross"] != 1100.0 {
		t.Fatalf("expected gross 1100, got %v", run["total_gross"])
	}
}

// TestProcessPayroll_NoActiveEmployees verifies that when there are no active
// employees (or none with a salary) the queued run completes without payslips.
func TestProcessPayroll_NoActiveEmployees(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(10).taxBrackets)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		// Return an empty employee list regardless of filters.
		if strings.EqualFold(entity, "employee") {
			return []map[string]any{}
		}
		return items
	}

	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	payload, _ := json.Marshal(map[string]any{
		"company_id":   "c1",
		"period_start": "2026-06-01",
		"period_end":   "2026-06-30",
		"pay_date":     "2026-06-30",
	})

	out, err := reg.Dispatch(ctx, "processPayroll", json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	run, payslips := finishTestPayroll(t, ctx, svc, repo, outbox, out.(*types.ProcessPayrollResponse).PayrollRunID)
	if run["status"] != "error" || len(payslips) != 0 {
		t.Fatalf("a run that pays nobody must be an error, got %#v, %#v", run, payslips)
	}
}

// TestProcessPayroll_AllSalariesMissing_MarksError verifies that a run with
// real employees whose salary data is all invalid is reported as "error", not
// silently reported as "completed" (which previously hid a run that paid
// nobody behind a status that looks like a clean, empty payroll).
func TestProcessPayroll_AllSalariesMissing_MarksError(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(10).taxBrackets)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		switch entity {
		case "employee":
			return []map[string]any{
				{
					"id":                "e1",
					"full_name":         "Alice",
					"employment_status": "active",
					"company_id":        "c1",
					// salary intentionally omitted/non-numeric.
					"salary": "n/a",
				},
			}
		default:
			return items
		}
	}

	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	payload, _ := json.Marshal(map[string]any{
		"company_id":   "c1",
		"period_start": "2026-06-01",
		"period_end":   "2026-06-30",
		"pay_date":     "2026-06-30",
	})

	out, err := reg.Dispatch(ctx, "processPayroll", json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	run, payslips := finishTestPayroll(t, ctx, svc, repo, outbox, out.(*types.ProcessPayrollResponse).PayrollRunID)
	if run["status"] != "error" {
		t.Fatalf("expected run status error when every salary was missing, got %#v", run["status"])
	}
	if len(payslips) != 0 {
		t.Fatalf("expected no payslips, got %d", len(payslips))
	}
}

// TestProcessPayroll_InactiveEmployeesExcluded verifies that employees whose
// employment_status is not 'active' must be excluded from the payroll run.
func TestProcessPayroll_InactiveEmployeesExcluded(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(0).taxBrackets)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		switch strings.ToLower(entity) {
		case "employee":
			return []map[string]any{
				// Active employee — must be included.
				{
					"id":                "e-active",
					"full_name":         "Alice Active",
					"salary":            2000.0,
					"employment_status": "active",
					"company_id":        "c1",
				},
				// Inactive employee — must be excluded.
				{
					"id":                "e-inactive",
					"full_name":         "Bob Inactive",
					"salary":            3000.0,
					"employment_status": "inactive",
					"company_id":        "c1",
				},
				// Terminated employee — must also be excluded.
				{
					"id":                "e-term",
					"full_name":         "Carol Terminated",
					"salary":            4000.0,
					"employment_status": "terminated",
					"company_id":        "c1",
				},
			}
		case "salarycomponent":
			return []map[string]any{}
		default:
			return items
		}
	}

	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	payload, _ := json.Marshal(map[string]any{
		"company_id":   "c1",
		"period_start": "2026-06-01",
		"period_end":   "2026-06-30",
		"pay_date":     "2026-06-30",
	})

	out, err := reg.Dispatch(ctx, "processPayroll", json.RawMessage(payload))
	if err != nil {
		t.Fatalf("processPayroll failed: %v", err)
	}
	res := out.(*types.ProcessPayrollResponse)
	run, payslips := finishTestPayroll(t, ctx, svc, repo, outbox, res.PayrollRunID)
	if run["employee_count"] != 1 {
		t.Fatalf("expected exactly 1 active employee in payroll run, got %v", run["employee_count"])
	}
	if len(payslips) != 1 {
		t.Fatalf("expected 1 payslip, got %d", len(payslips))
	}
	if payslips[0]["employee_id"] != "e-active" {
		t.Errorf("expected payslip for e-active, got %v", payslips[0]["employee_id"])
	}
}

// TestProcessPayroll_PercentageComponents verifies that salary components with
// calculation_type='percentage' apply their rate against the employee's base salary.
func TestProcessPayroll_PercentageComponents(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(0).taxBrackets)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		switch strings.ToLower(entity) {
		case "employee":
			return []map[string]any{
				{
					"id":                "e1",
					"full_name":         "Dave Developer",
					"salary":            1000.0,
					"employment_status": "active",
					"company_id":        "c1",
				},
			}
		case "salarycomponent":
			return []map[string]any{
				{
					// 10% percentage earning — adds 100 to gross.
					"id":               "sc-pct",
					"component_type":   "earning",
					"calculation_type": "percentage",
					"rate":             10.0,
					"amount":           0.0,
					"is_taxable":       false,
					"is_active":        true,
				},
			}
		default:
			return items
		}
	}

	outbox := &payrollTestOutbox{}
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	payload, _ := json.Marshal(map[string]any{
		"company_id":   "c1",
		"period_start": "2026-06-01",
		"period_end":   "2026-06-30",
		"pay_date":     "2026-06-30",
	})

	out, err := reg.Dispatch(ctx, "processPayroll", json.RawMessage(payload))
	if err != nil {
		t.Fatalf("processPayroll with percentage component failed: %v", err)
	}
	res := out.(*types.ProcessPayrollResponse)

	run, payslips := finishTestPayroll(t, ctx, svc, repo, outbox, res.PayrollRunID)
	if run["total_gross"] != 1100.0 {
		t.Errorf("expected total_gross=1100 (base+10%%), got %v", run["total_gross"])
	}
	if run["total_net"] != 1100.0 {
		t.Errorf("expected total_net=1100 (no tax, no deductions), got %v", run["total_net"])
	}
	if len(payslips) != 1 {
		t.Fatalf("expected 1 payslip, got %d", len(payslips))
	}
	if payslips[0]["total_earnings"] != 100.0 {
		t.Errorf("expected percentage earnings=100, got %v", payslips[0]["total_earnings"])
	}
}

func TestProcessPayroll_ForbiddenCrossCompany(t *testing.T) {
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	_, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{
		CompanyID: "other-co", PeriodStart: "2026-01-01", PeriodEnd: "2026-01-31",
	})
	if err == nil {
		t.Fatal("expected forbidden")
	}
}

func TestPayroll_HolidayIsNotAnUnpaidOrWorkingDay(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	// June 2026 has 22 working days under the Fri/Sat weekend; the Tuesday
	// 9 June holiday leaves 21, so 4,200 earns 200 a working day. Unpaid
	// leave on Mon 8 – Tue 9 June docks only the Monday.
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 4200.0, "employment_status": "active"})
	repo.Seed("LeaveType", map[string]any{"id": "unpaid", "tenant_id": "t1", "company_id": "c1", "is_paid": false})
	repo.Seed("LeaveRequest", map[string]any{"id": "lr", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-06-08", "end_date": "2026-06-09"})
	repo.Seed("CompanyHoliday", map[string]any{"id": "h", "tenant_id": "t1", "company_id": "c1", "name": "Holiday", "holiday_date": "2026-06-09"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	slips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": res.PayrollRunID}, 100, 0)
	if err != nil || len(slips) != 1 {
		t.Fatalf("payslips = %v (%v)", slips, err)
	}
	if slips[0]["unpaid_leave_days"] != 1.0 || slips[0]["unpaid_leave_deduction"] != 200.0 || slips[0]["gross_pay"] != 4000.0 {
		t.Fatalf("payslip = %v, want 1 unpaid day, 200 deducted, gross 4,000", slips[0])
	}
}
