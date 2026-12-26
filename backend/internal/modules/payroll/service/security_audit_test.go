package service

import (
	"context"
	"testing"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type stubPayrollAuthz struct {
	plugincaps.AuthorizationPort
	denyResource  string
	denyAction    string
	outOfScope    bool
	partialScope  bool
}

func (s stubPayrollAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if resource == s.denyResource && action == s.denyAction {
		return apperr.Forbidden("denied " + resource + ":" + action)
	}
	return nil
}

func (s stubPayrollAuthz) PassesDataScope(_ context.Context, _ string, _ map[string]any) bool {
	return !s.outOfScope
}

func (s stubPayrollAuthz) DataScopeType(_ context.Context, _ string) string {
	if s.partialScope {
		return "own"
	}
	return "all"
}

func (s stubPayrollAuthz) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	if s.partialScope {
		filters["created_by"] = "self"
	}
	return filters
}

func TestPayrollPIIGuards(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "hr"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada"})

	t.Run("GetPayrollYearSummary denies missing employeecompensation:view", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(plugincaps.CapAuthorization, stubPayrollAuthz{denyResource: "employeecompensation", denyAction: plugincaps.ActionView})
		svc := &Service{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}}
		if _, err := svc.GetPayrollYearSummary(ctx, payrolltypes.PayrollYearSummaryRequest{Year: 2026}); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})

	t.Run("GetPayrollYearSummary denies partial-company role", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(plugincaps.CapAuthorization, stubPayrollAuthz{partialScope: true})
		svc := &Service{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}}
		if _, err := svc.GetPayrollYearSummary(ctx, payrolltypes.PayrollYearSummaryRequest{Year: 2026}); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})

	t.Run("PayrollBankFile denies missing employeecompensation:view", func(t *testing.T) {
		p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: stubPayrollAuthz{denyResource: "employeecompensation", denyAction: plugincaps.ActionView}}
		if _, err := p.PayrollBankFile(ctx, payrolltypes.PayrollBankFileRequest{PayrollRunID: "run"}); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})

	t.Run("PayrollBankFile denies partial-company role", func(t *testing.T) {
		p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: stubPayrollAuthz{partialScope: true}}
		if _, err := p.PayrollBankFile(ctx, payrolltypes.PayrollBankFileRequest{PayrollRunID: "run"}); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})

	t.Run("settlementEmployee denies missing employeecompensation:view", func(t *testing.T) {
		p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: stubPayrollAuthz{denyResource: "employeecompensation", denyAction: plugincaps.ActionView}}
		if _, err := p.settlementEmployee(ctx, tenant.FromContext(ctx), "emp-1"); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})

	t.Run("settlementEmployee denies out-of-scope employee", func(t *testing.T) {
		p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: stubPayrollAuthz{outOfScope: true}}
		if _, err := p.settlementEmployee(ctx, tenant.FromContext(ctx), "emp-1"); !apperr.IsForbidden(err) {
			t.Fatalf("got err=%v, want forbidden", err)
		}
	})
}

type noopPayrollTx struct{ pgx.Tx }

func (noopPayrollTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func TestApplyApprovalOutcomeBlocksPaidApprover(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PayrollRun", map[string]any{
		"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": runCalculated, "currency": "USD", "total_net": 100.0,
	})
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "approver-1", "full_name": "Self Approver",
	})
	repo.Seed("Payslip", map[string]any{
		"id": "slip-1", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run-1",
		"employee_id": "emp-1", "status": "draft", "gross_pay": 100.0, "tax_amount": 0.0, "total_deductions": 0.0, "net_pay": 100.0,
	})
	p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: authztest.RealAuthorizationPort()}
	// Non-owner paid on the run must be rejected by applyApprovalOutcome.
	ctx := db.ContextWithTx(tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1", Role: "finance_manager"}), noopPayrollTx{})
	if err := p.applyApprovalOutcome(ctx, "run-1", approvalchain.StatusApproved, ""); !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden when paid approver decides run, got %v", err)
	}
}
