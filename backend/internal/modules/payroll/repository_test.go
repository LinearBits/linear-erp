package payroll

import (
	"context"
	"testing"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestRepository_EntityCRUDRoundTrip exercises the payroll entity tables through
// the platform CRUD port (the module's repository surface) for tenant-scoped
// create/get/list.
func TestRepository_EntityCRUDRoundTrip(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(mock)

	run, err := port.Create(ctx, payrolltypes.EntityPayrollRun, map[string]any{
		"id": "run-repo-1", "status": "draft", "run_number": "PR-001",
	})
	if err != nil {
		t.Fatalf("Create PayrollRun: %v", err)
	}
	if run["id"] != "run-repo-1" {
		t.Fatalf("created run=%v", run)
	}

	got, err := port.Get(ctx, payrolltypes.EntityPayrollRun, "run-repo-1")
	if err != nil {
		t.Fatalf("Get PayrollRun: %v", err)
	}
	if got == nil || got["status"] != "draft" {
		t.Fatalf("got=%v", got)
	}

	if _, err := port.Create(ctx, payrolltypes.EntityPayslip, map[string]any{
		"id": "slip-repo-1", "payroll_run_id": "run-repo-1", "gross_pay": 900.0, "net_pay": 900.0, "status": "draft",
	}); err != nil {
		t.Fatalf("Create Payslip: %v", err)
	}

	slips, _, err := port.List(ctx, payrolltypes.EntityPayslip, map[string]any{
		"payroll_run_id": "run-repo-1",
	}, 10, 0)
	if err != nil {
		t.Fatalf("List Payslip: %v", err)
	}
	if len(slips) != 1 {
		t.Fatalf("payslip count=%d want 1", len(slips))
	}

	comp, err := port.Create(ctx, payrolltypes.EntitySalaryComponent, map[string]any{
		"id": "sc-1", "name": "Base Salary", "status": "active",
	})
	if err != nil {
		t.Fatalf("Create SalaryComponent: %v", err)
	}
	if comp["name"] != "Base Salary" {
		t.Fatalf("component=%v", comp)
	}
}

func TestRepository_ApprovePayrollRunUsesCRUD(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed(payrolltypes.EntityPayrollRun, map[string]any{
		"id": "run-2", "tenant_id": "t1", "company_id": "c1", "status": "calculated",
	})
	mock.Seed(payrolltypes.EntityPayslip, map[string]any{
		"id": "slip-2", "tenant_id": "t1", "company_id": "c1",
		"payroll_run_id": "run-2", "gross_pay": 250.0, "net_pay": 250.0, "status": "draft",
	})

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinancePost, stubFinancePostPort{})

	res, err := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg, TxMgr: payrollTestTxManager{}})).ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{
		PayrollRunID: "run-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Processed || res.PayslipCount != 1 {
		t.Fatalf("res=%+v", res)
	}

	updated, err := crud.NewCRUDPort(mock).Get(ctx, payrolltypes.EntityPayrollRun, "run-2")
	if err != nil {
		t.Fatal(err)
	}
	if updated["status"] != "approved" {
		t.Fatalf("payroll run status=%v want approved", updated["status"])
	}
}
