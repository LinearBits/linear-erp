package service

import (
	"context"
	"errors"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestAuditSalaryEnumsRejectWrongTypes(t *testing.T) {
	for _, tc := range []struct {
		field     string
		normalize func(map[string]any, bool) error
	}{
		{"component_type", normalizeSalaryComponentType},
		{"calculation_type", normalizeSalaryCalculationType},
		{"applies_to", normalizeSalaryComponentScope},
	} {
		for _, raw := range []any{true, 12, []any{"fixed"}} {
			if err := tc.normalize(map[string]any{tc.field: raw}, true); err == nil {
				t.Fatalf("%s accepted %v", tc.field, raw)
			}
		}
	}
	for _, raw := range []any{nil, " "} {
		if err := normalizeSalaryComponentScope(map[string]any{"applies_to": raw}, false); err == nil {
			t.Fatalf("blank update changed selected component scope: %v", raw)
		}
	}
}

type auditAssignmentCRUD struct {
	plugincaps.CRUDPort
	errEntity string
	err       error
}

func (p auditAssignmentCRUD) Get(_ context.Context, entity, _ string) (map[string]any, error) {
	if entity == p.errEntity {
		return nil, p.err
	}
	return map[string]any{"company_id": "C1", "calculation_type": "fixed"}, nil
}

func (auditAssignmentCRUD) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func TestAuditSalaryAssignmentPreservesLookupErrors(t *testing.T) {
	want := errors.New("database unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1"})
	for _, entity := range []string{"SalaryComponent", "Employee"} {
		s := &Service{deps: pluginkit.ServiceDeps{CRUD: auditAssignmentCRUD{errEntity: entity, err: want}}}
		err := s.checkSalaryAssignment(ctx, "", map[string]any{"salary_component_id": "SC1", "employee_id": "E1"})
		if !errors.Is(err, want) {
			t.Fatalf("%s lookup = %v", entity, err)
		}
	}
}

func TestAuditSalaryAssignmentPersistsNormalizedIdentifiers(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1"})
	s := &Service{deps: pluginkit.ServiceDeps{CRUD: auditAssignmentCRUD{}}}
	data := map[string]any{"salary_component_id": " SC1 ", "employee_id": " E1 "}
	if err := s.checkSalaryAssignment(ctx, "", data); err != nil {
		t.Fatal(err)
	}
	if data["salary_component_id"] != "SC1" || data["employee_id"] != "E1" {
		t.Fatalf("persisted identities: %v", data)
	}
}

func TestCancelLoanRejectsSelfCancelOnRequestedAndApproved(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "T1", CompanyID: "C1", UserID: "user-1", EmployeeID: "emp-1",
	})
	for _, status := range []string{types.LoanRequested, types.LoanApproved} {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Company", map[string]any{"id": "C1", "tenant_id": "T1", "currency": "USD"})
		repo.Seed(types.EntityEmployeeLoan, map[string]any{
			"id": "loan-1", "tenant_id": "T1", "company_id": "C1", "employee_id": "emp-1",
			"principal": 1000.0, "installment_amount": 250.0, "outstanding": 0.0, "status": status,
		})
		port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
		if _, err := port.CancelLoan(ctx, types.LoanRequest{ID: "loan-1", Reason: "changed mind"}); !apperr.IsForbidden(err) {
			t.Fatalf("%s self-cancel err = %v, want Forbidden", status, err)
		}
	}
}

func TestPayItemAndLoanConfigProtectSystemFields(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "T1", CompanyID: "C1", UserID: "hr-1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "C1", "tenant_id": "T1", "currency": "USD"})
	repo.Seed("Employee", map[string]any{"id": "E1", "tenant_id": "T1", "company_id": "C1"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))

	itemCfg := &crud.EntityConfig{}
	svc.PayItemConfig()(itemCfg)
	itemCreate := map[string]any{
		"employee_id": "E1", "name": "Bonus", "kind": "earning", "amount": 50.0, "effective_date": "2026-06-15",
		"status": "approved", "source_type": "employee_loan", "source_id": "l-1", "paid_in_run_id": "r-1", "correction_hours": 5.0,
	}
	if err := itemCfg.BeforeCreate(ctx, itemCreate); err != nil {
		t.Fatal(err)
	}
	if itemCreate["status"] != types.PayItemDraft || itemCreate["source_type"] != types.PayItemSourceManual || itemCreate["source_id"] != nil || itemCreate["paid_in_run_id"] != nil {
		t.Fatalf("PayItem Create leaked system fields: %+v", itemCreate)
	}
	repo.Seed(types.EntityPayrollPayItem, map[string]any{
		"id": "pi-1", "tenant_id": "T1", "company_id": "C1", "employee_id": "E1",
		"name": "Bonus", "kind": "earning", "amount": 50.0, "effective_date": "2026-06-15",
		"status": types.PayItemDraft, "source_type": types.PayItemSourceManual, "source_line": 1,
	})
	itemMerged := map[string]any{
		"id": "pi-1", "employee_id": "E1", "name": "Bonus 2", "kind": "earning", "amount": 60.0, "effective_date": "2026-06-15",
		"status": types.PayItemApproved, "source_type": "final_settlement", "source_id": "s-1",
	}
	if err := itemCfg.BeforeUpdate(ctx, "pi-1", itemMerged); err != nil {
		t.Fatal(err)
	}
	if itemMerged["status"] != types.PayItemDraft || itemMerged["source_type"] != types.PayItemSourceManual || itemMerged["source_id"] != nil {
		t.Fatalf("PayItem Update altered system fields: %+v", itemMerged)
	}

	loanCfg := &crud.EntityConfig{}
	svc.LoanConfig()(loanCfg)
	loanCreate := map[string]any{
		"employee_id": "E1", "kind": "loan", "principal": 500.0, "installment_amount": 100.0, "first_deduction_date": "2026-07-01",
		"status": "active", "outstanding": 500.0, "approved_by": "spoof", "payment_account_id": "acc-1",
	}
	if err := loanCfg.BeforeCreate(ctx, loanCreate); err != nil {
		t.Fatal(err)
	}
	if loanCreate["status"] != types.LoanRequested || loanCreate["outstanding"] != 0 || loanCreate["approved_by"] != nil || loanCreate["payment_account_id"] != nil {
		t.Fatalf("Loan Create leaked system fields: %+v", loanCreate)
	}
	repo.Seed(types.EntityEmployeeLoan, map[string]any{
		"id": "ln-1", "tenant_id": "T1", "company_id": "C1", "employee_id": "E1",
		"kind": "loan", "principal": 500.0, "installment_amount": 100.0, "first_deduction_date": "2026-07-01",
		"status": types.LoanRequested, "outstanding": 0.0,
	})
	loanMerged := map[string]any{
		"id": "ln-1", "employee_id": "E1", "kind": "loan", "principal": 600.0, "installment_amount": 100.0, "first_deduction_date": "2026-07-01",
		"status": types.LoanApproved, "outstanding": 600.0, "journal_id": "je-spoof",
	}
	if err := loanCfg.BeforeUpdate(ctx, "ln-1", loanMerged); err != nil {
		t.Fatal(err)
	}
	if loanMerged["status"] != types.LoanRequested || loanMerged["outstanding"] != 0.0 || loanMerged["journal_id"] != nil {
		t.Fatalf("Loan Update altered system fields: %+v", loanMerged)
	}
}
