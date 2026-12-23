//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The register of a month holds every issued payslip of it, one row per
// person, and agrees with the runs, the liabilities and the payslip lines.
func TestPayrollRegisterAgreesWithRunsAndLiabilities(t *testing.T) {
	f := newPayrollFlow(t)
	f.exec(`UPDATE payroll_tax_brackets SET rate = 10 WHERE company_id = $1`, f.companyID)
	mona := f.employee("Mona", map[string]any{"salary": 3000, "employee_number": "E-1", "tax_id": "TX-1", "social_security_number": "SI-1", "nationality": "EG"})
	omar := f.employee("Omar", map[string]any{"salary": 2000, "employee_number": "E-2", "social_security_number": "SI-2"})
	component := func(name, kind string, code any, rate float64) string {
		return f.create(flowRunner, "SalaryComponent", map[string]any{"name": name, "component_type": kind, "calculation_type": "percentage", "rate": rate, "statutory_code": code, "is_active": true})
	}
	component("Fund, staff share", "deduction", "social_insurance", 5)
	employer := component("Fund, company share", "employer_contribution", "social_insurance", 8)
	component("Union", "deduction", nil, 1)
	require.Equal(t, http.StatusUnprocessableEntity, f.serve(f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/SalaryComponent",
		map[string]any{"name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 5, "statutory_code": "pension"}).Code)
	require.Equal(t, http.StatusUnprocessableEntity, f.edit("SalaryComponent", employer, map[string]any{"component_type": "earning"}), "the stored code goes with the new type")

	june := map[string]any{"period_from": "2026-06-01", "period_to": "2026-06-30"}
	regular := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	require.Empty(t, f.call(flowRunner, "getPayrollRegister", june)["employees"], "a run that is not approved is not in the month's register")
	draft := f.call(flowRunner, "getPayrollRegister", map[string]any{"payroll_run_id": regular["id"]})
	require.Len(t, draft["employees"], 2, "but it can be checked by itself")
	require.Equal(t, "2026-06-30", draft["period_to"])
	f.approveRun(regular["id"])
	bonus := f.create(flowRunner, "PayrollPayItem", map[string]any{"employee_id": mona, "name": "Bonus", "amount": 500, "effective_date": "2026-06-20"})
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": bonus})
	extra := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "run_type": "off_cycle"})
	f.approveRun(extra["id"])

	got := f.call(flowRunner, "getPayrollRegister", june)
	require.Empty(t, got["differences"])
	require.Len(t, got["runs"], 2)
	totals := got["totals"].(map[string]any)
	for field, column := range map[string]string{"gross": "total_gross", "tax": "total_tax", "deductions": "total_deductions", "net": "total_net", "employer_contributions": "total_employer_contributions"} {
		stored := f.row(`SELECT sum(`+column+`)::float8 AS v FROM payroll_runs WHERE company_id = $1`, f.companyID)["v"]
		require.InDelta(t, stored, totals[field], 0.001, field)
	}
	owed := got["owed"].(map[string]any)
	for liability, amount := range owed {
		stored := f.row(`SELECT coalesce(sum(outstanding), 0)::float8 AS v FROM payroll_liabilities WHERE company_id = $1 AND liability = $2`, f.companyID, liability)["v"]
		require.InDelta(t, stored, amount, 0.001, liability)
	}
	require.Greater(t, owed["income_tax"], 0.0)

	require.Len(t, got["employees"], 2)
	first, second := got["employees"].([]any)[0].(map[string]any), got["employees"].([]any)[1].(map[string]any)
	require.Equal(t, mona, first["employee_id"])
	require.Equal(t, omar, second["employee_id"])
	require.EqualValues(t, 2, first["payslips"], "the bonus run and the month in one row")
	require.EqualValues(t, 3500, first["totals"].(map[string]any)["gross"])
	require.Equal(t, []any{"TX-1", "SI-1", "EG"}, []any{first["tax_id"], first["social_security_number"], first["nationality"]})
	require.Nil(t, first["missing"])
	require.Equal(t, []any{"tax_id"}, second["missing"])

	scheme := got["statutory"].([]any)
	require.Len(t, scheme, 1)
	require.Equal(t, "social_insurance", scheme[0].(map[string]any)["code"])
	staff := f.row(`SELECT sum(l.amount)::float8 AS v FROM payslip_lines l WHERE l.company_id = $1 AND l.name = 'Fund, staff share'`, f.companyID)["v"]
	company := f.row(`SELECT sum(l.amount)::float8 AS v FROM payslip_lines l WHERE l.company_id = $1 AND l.name = 'Fund, company share'`, f.companyID)["v"]
	require.InDelta(t, staff, scheme[0].(map[string]any)["employee"], 0.001)
	require.InDelta(t, company, scheme[0].(map[string]any)["employer"], 0.001)

	// A run that was reversed leaves the register.
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": extra["id"], "reason": "wrong bonus", "reversal_date": "2026-06-30"})
	require.EqualValues(t, 5000, f.call(flowRunner, "getPayrollRegister", june)["totals"].(map[string]any)["gross"])

	f.refused(flowRunner, "getPayrollRegister", map[string]any{"period_from": "2026-06-30", "period_to": "2026-06-01"}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "getPayrollRegister", map[string]any{"period_from": "2024-06-30", "period_to": "2026-06-01"}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "getPayrollRegister", map[string]any{}, http.StatusUnprocessableEntity)

	other := newPayrollFlow(t)
	require.Empty(t, other.call(flowRunner, "getPayrollRegister", june)["employees"])
	require.Empty(t, other.call(flowRunner, "getPayrollRegister", map[string]any{"payroll_run_id": regular["id"]})["employees"])
}

// Seeing payroll runs is not enough: the register names what each person is
// paid and their numbers, so it takes the compensation permission too.
func TestPayrollRegisterNeedsCompensationPermission(t *testing.T) {
	f := newPayrollFlow(t)
	deps := f.deps
	deps.Registry = pluginkit.NewServiceRegistry()
	deps.Registry.Register(plugincaps.CapAuthorization, payDeniedPort{})
	pay := payrollservice.New(deps)
	ctx := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: flowRunner, Role: "manager"})
	_, err := pay.GetPayrollRegister(ctx, payrolltypes.PayrollRegisterRequest{PeriodFrom: "2026-06-01", PeriodTo: "2026-06-30"})
	require.True(t, apperr.IsForbidden(err), "%v", err)
}
