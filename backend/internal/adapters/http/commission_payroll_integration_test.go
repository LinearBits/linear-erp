//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/commissions"
	commissionsservice "github.com/LinearBits/linear-erp/internal/modules/commissions/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// commissionPayFlow is a payroll company that uses Commissions.
type commissionPayFlow struct {
	*payrollFlow
	commission http.Handler
	svc        *commissionsservice.Service
}

func newCommissionPayFlow(t *testing.T) *commissionPayFlow {
	t.Helper()
	f := &commissionPayFlow{payrollFlow: newPayrollFlow(t)}
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM commission_entries WHERE tenant_id = $1`, f.tenantID)
	})
	module := commissions.NewModule(f.deps)
	module.RegisterRoutes(chi.NewRouter())
	module.RegisterCapabilities(f.deps.Registry, nil)
	f.svc = commissionsservice.New(f.deps)
	f.commission = residualFunctionHandler(t, f.tenantID, f.companyID, "commission-manager", repository.NewPostgresEntityRepository(f.db), func(reg *functions.Registry) {
		commissionsservice.RegisterFunctions(reg, f.svc)
	})
	return f
}

func (f *commissionPayFlow) withPayroll(settings map[string]any) {
	f.t.Helper()
	f.call(flowApprover, "updateHRSettings", settings)
}

// entry writes commission earned on a day and approves it, which books it.
func (f *commissionPayFlow) entry(employee string, amount float64, earned string) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO commission_entries (id, tenant_id, company_id, employee_id, entry_type, status, commission_amount, earned_date)
		VALUES ($1, $2, $3, $4, 'manual', 'pending', $5, $6)`, id, f.tenantID, f.companyID, employee, amount, earned)
	require.Equal(f.t, "", f.act("approveCommissionEntries", id, nil))
	return id
}

// act runs a commission action on one entry and returns why it was refused.
func (f *commissionPayFlow) act(fn, id string, extra map[string]any) string {
	f.t.Helper()
	data := map[string]any{"ids": []string{id}}
	for k, v := range extra {
		data[k] = v
	}
	out := decodeFunctionData(f.t, f.serve(f.commission, f.tenantID, f.companyID, "", http.MethodPost, "/"+fn, data), fn)
	result := out["results"].([]any)[0].(map[string]any)
	refusal, _ := result["error"].(string)
	require.Equal(f.t, refusal == "", result["ok"], "%v", result)
	return refusal
}

func (f *commissionPayFlow) stored(id string) map[string]any {
	f.t.Helper()
	return f.row(`SELECT status, payroll_item_id, payment_method, payment_reference, paid_at, paid_by FROM commission_entries WHERE id = $1`, id)
}

// owes is the balance of an account: credits less debits.
func (f *commissionPayFlow) owes(code string) float64 {
	f.t.Helper()
	return f.row(`SELECT COALESCE(round(sum(l.credit - l.debit), 2), 0)::float8 AS owed FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
		JOIN chart_of_accounts a ON a.id = l.account_id WHERE j.company_id = $1 AND a.account_code LIKE '%' || $2`, f.companyID, code)["owed"].(float64)
}

var juneRun = map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"}

// Approved commission goes on the payslip, is booked once, and reads paid when
// the payslip is. A payment that came back makes it owed again.
func TestCommissionPaidThroughPayroll(t *testing.T) {
	f := newCommissionPayFlow(t)
	mona := f.employee("Mona", map[string]any{"salary": 1000})
	omar := f.employee("Omar", map[string]any{"salary": 500})

	// Off, payroll leaves commission alone and it is paid as before.
	direct := f.entry(mona, 70, "2026-06-03")
	run := f.run(juneRun)
	require.EqualValues(t, 1000, f.slip(run["id"], mona)["gross_pay"])
	require.EqualValues(t, 0, f.slip(run["id"], mona)["commission_pay"])
	require.Equal(t, 0, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1`, f.companyID))
	f.call(flowApprover, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
	require.Equal(t, "", f.act("markCommissionEntriesPaid", direct, map[string]any{"payment_method": "bank"}))

	f.withPayroll(map[string]any{"commission_with_payroll": true, "commission_pay_name": "  Shop commission "})
	first, second := f.entry(mona, 100.25, "2026-06-10"), f.entry(mona, 50, "2026-06-20")
	back, july := f.entry(mona, -30, "2026-06-25"), f.entry(mona, 40, "2026-07-02")
	owing := f.entry(omar, -20, "2026-06-12")
	require.EqualValues(t, 140.25, f.owes("2160"))
	require.Contains(t, f.act("markCommissionEntriesPaid", first, map[string]any{"payment_method": "bank"}), "paid with payroll")

	run = f.run(juneRun)
	slip := f.slip(run["id"], mona)
	require.EqualValues(t, 1120.25, slip["gross_pay"])
	require.EqualValues(t, 1120.25, slip["taxable_pay"])
	require.EqualValues(t, 120.25, slip["one_off_taxable"])
	require.EqualValues(t, 120.25, slip["commission_pay"])
	require.EqualValues(t, 500, f.slip(run["id"], omar)["gross_pay"], "commission to take back waits for commission that covers it")
	item := f.row(`SELECT * FROM payroll_pay_items WHERE company_id = $1`, f.companyID)
	require.Equal(t, "Shop commission", item["name"])
	require.Equal(t, "in_run", item["status"])
	require.Equal(t, "commission", item["source_type"])
	require.Equal(t, "2026-06-25", item["effective_date"])
	require.NotEmpty(t, item["approved_by"])
	for _, id := range []string{first, second, back} {
		require.Equal(t, item["id"], f.stored(id)["payroll_item_id"])
		require.Equal(t, "approved", f.stored(id)["status"])
	}
	for _, id := range []string{july, owing} {
		require.Nil(t, f.stored(id)["payroll_item_id"])
	}

	// On a payslip, it is not paid, voided or cancelled any other way.
	f.withPayroll(map[string]any{"commission_with_payroll": false})
	require.Contains(t, f.act("markCommissionEntriesPaid", first, map[string]any{"payment_method": "bank"}), "on a pay item")
	require.Contains(t, f.act("voidCommissionEntries", first, map[string]any{"reason": "x"}), "on a pay item")
	f.refused(flowApprover, "cancelPayrollPayItem", map[string]any{"id": item["id"], "reason": "x"}, http.StatusConflict)
	f.withPayroll(map[string]any{"commission_with_payroll": true})

	id := run["id"].(string)
	f.approveRun(id)
	require.Equal(t, map[string]float64{"6000": 1500, "2160": 120.25, "2110": -1620.25}, f.journal("payroll-run:"+id))
	require.EqualValues(t, 20, f.owes("2160"), "what is left is July's and Omar's")
	pay := map[string]any{"payroll_run_id": id, "payment_id": uuid.NewString(), "payment_date": "2026-06-30"}
	f.call(flowRunner, "payPayrollRun", pay)
	require.Equal(t, true, f.call(flowRunner, "payPayrollRun", pay)["already_paid"])
	paid := f.stored(first)
	require.Equal(t, "paid", paid["status"])
	require.Equal(t, "payroll", paid["payment_method"])
	require.Equal(t, run["run_number"], paid["payment_reference"])
	require.Equal(t, flowRunner, paid["paid_by"])
	require.NotNil(t, paid["paid_at"])
	require.Equal(t, "paid", f.stored(back)["status"])
	require.Equal(t, "approved", f.stored(july)["status"])
	require.Equal(t, 3, f.count(`SELECT count(*) FROM event_outbox WHERE tenant_id = $1 AND entity_id = ANY ($2) AND payload_json::text LIKE '%"paid"%'`, f.tenantID, []string{first, second, back}))

	f.call(flowApprover, "markPayslipPaymentFailed", map[string]any{"payslip_id": slip["id"], "return_id": uuid.NewString(), "reason": "closed account", "return_date": "2026-06-30"})
	returned := f.stored(first)
	require.Equal(t, "approved", returned["status"])
	require.Nil(t, returned["paid_at"])
	require.Nil(t, returned["payment_method"])
	require.Equal(t, item["id"], returned["payroll_item_id"], "the payslip still pays it")
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payment_id": uuid.NewString(), "payment_date": "2026-06-30"})
	require.Equal(t, "paid", f.stored(first)["status"])
	require.EqualValues(t, 20, f.owes("2160"))

	// July nets what was taken back since, once.
	f.entry(mona, -15, "2026-07-05")
	next := f.run(map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31"})
	require.EqualValues(t, 25, f.slip(next["id"], mona)["commission_pay"])

	f.requireTenantOnly("commission_entries", "payroll_pay_items")
	stranger := tenant.WithScope(f.ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: f.companyID, UserID: flowRunner, Role: "admin"})
	require.NoError(t, f.svc.UnsettleCommission(stranger, []string{item["id"].(string)}))
	require.Equal(t, "paid", f.stored(first)["status"], "another tenant moves nothing")
}

// A run undone leaves the commission for the next one, on the same pay item.
// Cancelling that item gives the commission back.
func TestCommissionSurvivesUndonePayroll(t *testing.T) {
	f := newCommissionPayFlow(t)
	f.withPayroll(map[string]any{"commission_with_payroll": true, "commission_taxable": false})
	mona := f.employee("Mona", map[string]any{"salary": 1000})
	entry := f.entry(mona, 200, "2026-06-10")

	run := f.run(juneRun)
	require.EqualValues(t, 1000, f.slip(run["id"], mona)["taxable_pay"], "not taxed, by the company's setting")
	f.approveRun(run["id"])
	require.EqualValues(t, 0, f.owes("2160"))
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong", "reversal_date": "2026-06-30"})
	require.EqualValues(t, 200, f.owes("2160"))
	require.EqualValues(t, 0, f.owes("6000"))
	require.EqualValues(t, -200, f.owes("6050"), "the commission is still the cost it was")

	again := f.run(juneRun)
	require.EqualValues(t, 200, f.slip(again["id"], mona)["commission_pay"])
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1`, f.companyID))
	f.call(flowApprover, "cancelPayrollRun", map[string]any{"payroll_run_id": again["id"]})
	item := f.stored(entry)["payroll_item_id"]
	require.NotNil(t, item)
	f.call(flowApprover, "cancelPayrollPayItem", map[string]any{"id": item, "reason": "paid in cash"})
	require.Nil(t, f.stored(entry)["payroll_item_id"])
	require.Contains(t, f.act("markCommissionEntriesPaid", entry, map[string]any{"payment_method": "bank"}), "paid with payroll")
	f.withPayroll(map[string]any{"commission_with_payroll": false})
	require.Equal(t, "", f.act("markCommissionEntriesPaid", entry, map[string]any{"payment_method": "bank"}))
	f.withPayroll(map[string]any{"commission_with_payroll": true})
	require.EqualValues(t, 0, f.slip(f.run(juneRun)["id"], mona)["commission_pay"], "paid once")
	require.EqualValues(t, 0, f.owes("2160"))
}

// Two people run payroll at once, and a penalty comes out of commission alone.
func TestCommissionRunTwiceAtOnceAndLessAPenalty(t *testing.T) {
	f := newCommissionPayFlow(t)
	f.withPayroll(map[string]any{"commission_with_payroll": true})
	mona := f.employee("Mona", map[string]any{"salary": 1000})
	for range 5 {
		f.entry(mona, 20, "2026-06-10")
	}
	penalty := f.create(flowRunner, "PayrollPayItem", map[string]any{"employee_id": mona, "name": "Till shortage", "kind": "deduction", "amount": 30, "effective_date": "2026-06-01"})
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": penalty})
	offCycle := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "run_type": "off_cycle", "employee_ids": []string{mona}}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/processPayroll", offCycle)
		})
	}
	wg.Wait()
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1 AND source_type = 'commission'`, f.companyID))
	require.Equal(t, 5, f.count(`SELECT count(*) FROM commission_entries e JOIN payroll_pay_items i ON i.id = e.payroll_item_id WHERE i.company_id = $1 AND i.amount = 100`, f.companyID))
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payslips WHERE company_id = $1 AND commission_pay = 100 AND status = 'draft'`, f.companyID))

	run := f.row(`SELECT payroll_run_id AS id FROM payslips WHERE company_id = $1`, f.companyID)
	f.approveRun(run["id"])
	require.Equal(t, map[string]float64{"6000": -30, "2160": 100, "2110": -70}, f.journal("payroll-run:"+run["id"].(string)))
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "x", "reversal_date": "2026-06-30"})
	require.EqualValues(t, 0, f.owes("6000"))
	require.EqualValues(t, 100, f.owes("2160"))
}

// The final settlement shows commission still owed, and the final run pays it.
func TestLeaversCommissionOnTheFinalRun(t *testing.T) {
	f := newCommissionPayFlow(t)
	f.today("2026-06-20")
	f.leaverSettings()
	mona := f.employee("Mona", map[string]any{"salary": 3000, "hire_date": "2024-07-01", "employment_status": "terminated", "termination_date": "2026-06-30", "leaving_status": "resigned"})
	entry := f.entry(mona, 80, "2026-06-15")
	draft := f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona})
	require.EqualValues(t, 80, draft["commission_owed"])
	require.Equal(t, false, draft["commission_with_payroll"])
	f.withPayroll(map[string]any{"commission_with_payroll": true})
	id := map[string]any{"id": draft["id"]}
	require.Equal(t, true, settlementOf(f.call(flowRunner, "getFinalSettlement", id))["commission_with_payroll"])
	f.call(flowApprover, "approveFinalSettlement", id)
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "run_type": "final", "employee_ids": []string{mona}})
	require.EqualValues(t, 80, f.slip(run["id"], mona)["commission_pay"])
	f.approveRun(run["id"])
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": run["id"], "payment_date": "2026-06-30"})
	require.Equal(t, "paid", f.stored(entry)["status"])
	require.EqualValues(t, 0, settlementOf(f.call(flowRunner, "getFinalSettlement", id))["commission_owed"])
}
