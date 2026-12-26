package service

import (
	"context"
	"fmt"
	"testing"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type bankFileEmployeeReads struct {
	plugincaps.CRUDPort
	get, list int
}

func (r *bankFileEmployeeReads) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "Employee" {
		r.get++
	}
	return r.CRUDPort.Get(ctx, entity, id)
}

func (r *bankFileEmployeeReads) List(ctx context.Context, entity string, filter map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Employee" {
		r.list++
	}
	return r.CRUDPort.List(ctx, entity, filter, limit, offset)
}

func TestPayrollBankFileBatchesPayeeAccounts(t *testing.T) {
	const count = pagination.InternalScanBatch + 1
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PayrollRun", map[string]any{"id": "run", "tenant_id": "t1", "company_id": "c1", "status": "approved", "currency": "USD", "total_net": float64(count*1234) / 100})
	for i := range count {
		id := fmt.Sprintf("employee-%04d", i)
		account := "fixture-account-" + id
		if i == count-1 {
			account = ""
		}
		repo.Seed("Employee", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "bank_account_number": account})
		repo.Seed("Payslip", map[string]any{"id": "slip-" + id, "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run",
			"employee_id": id, "employee_name": id, "net_pay": 12.34, "status": "finalized"})
	}
	reads := &bankFileEmployeeReads{CRUDPort: crud.NewCRUDPort(repo)}
	service := &payrollRunPort{crud: reads, authz: authztest.RealAuthorizationPort()}
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "owner"})
	out, err := service.PayrollBankFile(ctx, payrolltypes.PayrollBankFileRequest{PayrollRunID: "run"})
	if err != nil {
		t.Fatal(err)
	}
	if reads.get != 0 || reads.list != 2 {
		t.Errorf("employee reads by ID/batch = %d/%d, want 0/2", reads.get, reads.list)
	}
	if len(out.Transfers) != count-1 || len(out.WithoutAccount) != 1 || out.Total != float64((count-1)*1234)/100 {
		t.Fatalf("transfers=%d without account=%d total=%v", len(out.Transfers), len(out.WithoutAccount), out.Total)
	}
	if out.Transfers[0].BankAccount != "fixture-account-employee-0000" {
		t.Fatal("the first transfer is missing its employee's account")
	}
}

func TestPayrollBankFileRejectsPartialOrInvalidPaymentData(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "owner"})
	for _, tc := range []struct {
		name, runStatus, slipStatus string
		total, slipAmount           any
		want                        apperr.Code
	}{
		{"missing from run", "approved", "finalized", 200.0, 100.0, apperr.CodeConflict},
		{"more than run", "approved", "finalized", 100.0, 200.0, apperr.CodeConflict},
		{"mixed payment status", "paid", "finalized", 100.0, 100.0, apperr.CodeConflict},
		{"malformed net", "approved", "finalized", 100.0, "bad", apperr.CodeValidation},
		{"negative net", "approved", "finalized", 100.0, -100.0, apperr.CodeValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("PayrollRun", map[string]any{"id": "run", "tenant_id": "t1", "company_id": "c1", "status": tc.runStatus, "currency": "USD", "total_net": tc.total})
			repo.Seed("Payslip", map[string]any{
				"id": "slip", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run",
				"employee_id": "emp", "status": tc.slipStatus, "net_pay": tc.slipAmount,
			})
			service := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: authztest.RealAuthorizationPort()}
			_, err := service.PayrollBankFile(ctx, payrolltypes.PayrollBankFileRequest{PayrollRunID: "run"})
			if apperr.ToCode(err) != tc.want {
				t.Fatalf("error = %v, want %s", err, tc.want)
			}
		})
	}
}

type bankFileEmployeeFilters struct {
	plugincaps.CRUDPort
	filters []map[string]any
}

func (r *bankFileEmployeeFilters) List(ctx context.Context, entity string, filter map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Employee" {
		r.filters = append(r.filters, filter)
	}
	return r.CRUDPort.List(ctx, entity, filter, limit, offset)
}

// A leaver is archived; the run still pays their last salary to their bank
// account, so the account is read from the archived record too.
func TestPayrollBankFileReadsArchivedLeaversAccounts(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PayrollRun", map[string]any{"id": "run", "tenant_id": "t1", "company_id": "c1", "status": "approved", "currency": "USD", "total_net": 100.0})
	repo.Seed("Employee", map[string]any{"id": "leaver", "tenant_id": "t1", "company_id": "c1", "bank_account_number": "acct", "archived": true})
	repo.Seed("Payslip", map[string]any{"id": "slip", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run",
		"employee_id": "leaver", "employee_name": "Leaver", "net_pay": 100.0, "status": "finalized"})
	reads := &bankFileEmployeeFilters{CRUDPort: crud.NewCRUDPort(repo)}
	service := &payrollRunPort{crud: reads, authz: authztest.RealAuthorizationPort()}
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "owner"})
	if _, err := service.PayrollBankFile(ctx, payrolltypes.PayrollBankFileRequest{PayrollRunID: "run"}); err != nil {
		t.Fatal(err)
	}
	if len(reads.filters) != 1 || reads.filters[0]["include_archived"] != true {
		t.Fatalf("employee reads %v must include archived leavers", reads.filters)
	}
}
