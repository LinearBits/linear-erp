package payroll

import (
	"context"
	"errors"
	"testing"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type failingPayrollFinance struct {
	stubFinancePostPort
	err error
}

type payrollChangedAggregate struct{ plugincaps.CRUDPort }

func (payrollChangedAggregate) Sum(context.Context, string, string, map[string]any) (float64, error) {
	return 9999, nil
}

func TestPayrollJournalMatchesLockedPayslips(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PayrollRun", map[string]any{"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": "calculated", "created_by_id": "runner-1"})
	repo.Seed("Payslip", map[string]any{"id": "slip-1", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run-1", "gross_pay": 1500.0, "net_pay": 1500.0, "status": "draft"})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapFinancePost, stubFinancePostPort{})
	port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: payrollChangedAggregate{crud.NewCRUDPort(repo)}, Registry: registry, TxMgr: payrollTestTxManager{}}))
	result, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalNetPay != 1500 {
		t.Fatalf("journal total includes payslips outside the locked processing set: %v", result.TotalNetPay)
	}
}

func (f failingPayrollFinance) PostJournalEntry(context.Context, plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	return plugincaps.JournalPostResult{ValidationErrors: []string{"account unavailable"}}, f.err
}

func TestPayrollDoesNotFinalizeWhenJournalFails(t *testing.T) {
	for _, failure := range []struct {
		name string
		err  error
	}{
		{"posting error", errors.New("finance unavailable")},
		{"posting rejected", nil},
	} {
		t.Run(failure.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
			repo := testutil.NewMockEntityRepository()
			repo.Seed("PayrollRun", map[string]any{"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": "calculated", "created_by_id": "runner-1"})
			repo.Seed("Payslip", map[string]any{"id": "slip-1", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run-1", "gross_pay": 1500.0, "net_pay": 1500.0, "status": "draft"})
			registry := pluginkit.NewServiceRegistry()
			registry.Register(plugincaps.CapFinancePost, failingPayrollFinance{err: failure.err})
			port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: payrollTestTxManager{}}))
			result, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"})
			if err == nil || result.Processed {
				t.Fatalf("payroll completed despite failed journal: result=%+v err=%v", result, err)
			}
			run, err := repo.Get(ctx, "PayrollRun", "run-1")
			if err != nil || run["status"] != "calculated" {
				t.Fatalf("payroll changed: %v %v", run, err)
			}
			slip, err := repo.Get(ctx, "Payslip", "slip-1")
			if err != nil || slip["status"] != "draft" {
				t.Fatalf("payslip changed: %v %v", slip, err)
			}
		})
	}
}
