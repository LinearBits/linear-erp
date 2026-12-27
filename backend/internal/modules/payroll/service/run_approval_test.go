package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// approvalRule is the company's own approval rule; names are the records it
// speaks of.
type approvalRule struct {
	names  []string
	answer map[string]any
}

func (r approvalRule) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: r.answer, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (approvalRule) HasTables(context.Context, string) (bool, error)      { return true, nil }
func (approvalRule) IsPublished(context.Context, string) (bool, error)    { return true, nil }
func (r approvalRule) OwnTexts(context.Context, string) ([]string, error) { return r.names, nil }

// A run is approved without a request only by somebody the company's approval
// rule asks, when that rule speaks of payroll runs.
func TestApprovingARunFollowsTheCompanysApprovalRule(t *testing.T) {
	payroll := []string{approvalchain.RecordPayrollRun}
	for name, tc := range map[string]struct {
		rule    approvalRule
		role    string
		refused string
	}{
		"no rule of the company's own":          {approvalRule{answer: map[string]any{"primary_approver_role": "company_admin"}}, "finance_manager", ""},
		"a rule about other records":            {approvalRule{names: []string{approvalchain.RecordPurchaseOrder}, answer: map[string]any{"primary_approver_role": "company_admin"}}, "finance_manager", ""},
		"the rule asks somebody else":           {approvalRule{names: payroll, answer: map[string]any{"primary_approver_role": "company_admin"}}, "finance_manager", "to a company admin"},
		"the rule asks two roles, not this one": {approvalRule{names: payroll, answer: map[string]any{"primary_approver_role": "supervisor"}}, "finance_manager", "to a supervisor or company admin"},
		"the rule asks this role":               {approvalRule{names: payroll, answer: map[string]any{"primary_approver_role": "finance_manager"}}, "finance_manager", ""},
		"the company administrator":             {approvalRule{names: payroll, answer: map[string]any{"primary_approver_role": "finance_manager"}}, "company_admin", ""},
		"the rule asks nobody":                  {approvalRule{names: payroll, answer: map[string]any{"auto_approve": true}}, "finance_manager", ""},
	} {
		t.Run(name, func(t *testing.T) {
			runner.Register(tc.rule)
			t.Cleanup(func() { runner.Register(nil) })
			repo := testutil.NewMockEntityRepository()
			run := map[string]any{"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": runCalculated, "currency": "USD", "total_net": 900.0}
			repo.Seed("PayrollRun", run)
			p := &payrollRunPort{crud: crud.NewCRUDPort(repo), authz: authztest.RealAuthorizationPort()}
			ctx := db.ContextWithTx(tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver", Role: tc.role}), noopPayrollTx{})
			err := p.refuseWorkflowDecidedRun(ctx, run)
			if tc.refused == "" && err != nil {
				t.Fatalf("err = %v, want it to be approved", err)
			}
			if tc.refused != "" && (!apperr.IsConflict(err) || !strings.Contains(err.Error(), tc.refused)) {
				t.Fatalf("err = %v, want a refusal that says %q", err, tc.refused)
			}
		})
	}
}
