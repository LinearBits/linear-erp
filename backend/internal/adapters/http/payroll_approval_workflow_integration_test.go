//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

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
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPayrollRunApprovalThroughWorkflow takes a payroll run through its
// approval request: an approval chain covers payroll runs, so a direct
// approval is refused and the run is submitted; the chain's decision posts
// the accrual once, a reversal posts its mirror once, and a rejected run is
// sent back (cancelled) so the period can be run again. Each move publishes
// its payroll_run event.
func TestPayrollRunApprovalThroughWorkflow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	pool, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Payroll WF Tenant", "Payroll WF Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{
			"approval_workflows", "approval_chains", "payroll_liabilities", "payroll_leave_days",
			"transaction_ledgers", "journals", "payslip_lines", "payslips", "payroll_runs",
			"payroll_tax_brackets", "employees", "chart_of_accounts", "event_outbox", "audit_logs",
		} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, up_to, rate, sort_order) VALUES ($1, $2, $3, 'No tax', NULL, 0, 0)`,
		uuid.NewString(), tenantID, companyID)
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, salary, salary_type, hire_date)
		VALUES ($1, $2, $3, 'Salaried', 'active', 6000, 'monthly', '2025-01-01')`, uuid.NewString(), tenantID, companyID)
	mustExec(`INSERT INTO approval_chains (id, tenant_id, company_id, name, record_type, is_active, stages, created_at, updated_at, version)
		VALUES ($1, $2, $3, 'Payroll sign-off', 'payroll_run', true, '[{"name":"Finance","approver":{"type":"role","role":"manager"},"required_approvals":1}]', now(), now(), 1)`,
		uuid.NewString(), tenantID, companyID)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	txMgr := typedrepo.NewTxManager(pool)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: pool, EventBus: events.NewBus(), TxMgr: txMgr, Outbox: outbox.NewPostgresOutbox(pool)})
	fin := financeservice.NewService(deps, finrepo.NewRepository(pool))
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	if cal, ok := hrservice.NewService(deps).(plugincaps.HRCalendarPort); ok {
		deps.Registry.Register(plugincaps.CapHRCalendar, cal)
	}
	calc := payrollservice.New(deps)
	runs := payroll.NewPayrollRunPort(deps)

	as := func(user, role string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: role})
	}
	const wfApproverID = "00000000-0000-4000-8000-000000000c02"
	runner, approver := as("00000000-0000-4000-8000-000000000c01", "manager"), as(wfApproverID, "manager")
	if _, err := fin.SeedChartOfAccounts(runner, financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatalf("seed chart: %v", err)
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	runStatus := func(id string) string {
		t.Helper()
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM payroll_runs WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	decide := func(requestID, decision, reason string) {
		t.Helper()
		err := txMgr.WithTx(approver, func(txCtx context.Context, _ db.Tx) error {
			row, err := crudPort.Get(txCtx, approvalchain.RequestEntity, requestID)
			if err != nil {
				return err
			}
			row[approvalchain.HistoryField] = []map[string]any{{approvalchain.HistoryDecisionKey: decision, approvalchain.HistoryReasonKey: reason}}
			return approvalchain.ApplyOutcome(txCtx, row, decision)
		})
		if err != nil {
			t.Fatalf("deciding %s: %v", decision, err)
		}
	}
	events := func(runID string) map[string]int {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT event_type, count(*) FROM event_outbox WHERE entity_id = $1 GROUP BY 1`, runID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var name string
			var n int
			if err := rows.Scan(&name, &n); err != nil {
				t.Fatal(err)
			}
			out[name] = n
		}
		return out
	}

	started, err := calc.ProcessPayroll(runner, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30"})
	if err != nil || started.Status != "calculated" {
		t.Fatalf("processPayroll = %+v, %v", started, err)
	}
	req := payrolltypes.PayrollRunRequest{PayrollRunID: started.PayrollRunID}

	// The chain decides payroll runs: nobody approves one directly.
	if _, err := runs.ApprovePayrollRun(approver, req); !apperr.IsConflict(err) {
		t.Fatalf("a run the chain covers was approved directly: %v", err)
	}
	submitted, err := runs.SubmitPayrollRun(runner, req)
	if err != nil || submitted.Status != "pending" || submitted.ApprovalRequestID == "" || submitted.ApprovalChain != "Payroll sign-off" {
		t.Fatalf("submit = %+v, %v", submitted, err)
	}
	again, err := runs.SubmitPayrollRun(runner, req)
	if err != nil || again.ApprovalRequestID != submitted.ApprovalRequestID {
		t.Fatalf("resubmitting made another request: %+v, %v", again, err)
	}
	if runStatus(started.PayrollRunID) != "calculated" {
		t.Fatal("a submitted run moved before its decision")
	}

	decide(submitted.ApprovalRequestID, approvalchain.StatusApproved, "")
	if runStatus(started.PayrollRunID) != "approved" {
		t.Fatal("the chain's approval did not approve the run")
	}
	accrualKey := "payroll-run:" + started.PayrollRunID
	if n := count(`SELECT count(*) FROM journals WHERE company_id = $1 AND dedupe_key = $2`, companyID, accrualKey); n != 1 {
		t.Fatalf("accrual journals = %d, want 1", n)
	}
	var approvedBy string
	_ = pool.QueryRow(ctx, `SELECT COALESCE(approved_by, '') FROM payroll_runs WHERE id = $1`, started.PayrollRunID).Scan(&approvedBy)
	if approvedBy != wfApproverID {
		t.Fatalf("approved_by = %q, want the deciding approver", approvedBy)
	}

	// Reversal mirrors the accrual once and frees the period.
	reversed, err := runs.ReversePayrollRun(approver, payrolltypes.ReversePayrollRunRequest{PayrollRunID: started.PayrollRunID, Reason: "wrong bonus"})
	if err != nil || !reversed.Reversed || reversed.JournalEntryID == "" {
		t.Fatalf("reverse = %+v, %v", reversed, err)
	}
	var net float64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(l.debit - l.credit), 0) FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
		WHERE j.company_id = $1 AND j.dedupe_key IN ($2, $3)`, companyID, accrualKey, "payroll-run-reversal:"+started.PayrollRunID).Scan(&net); err != nil || net != 0 {
		t.Fatalf("accrual and reversal do not cancel out: %v (%v)", net, err)
	}
	if n := count(`SELECT count(*) FROM journals WHERE company_id = $1 AND dedupe_key = $2`, companyID, "payroll-run-reversal:"+started.PayrollRunID); n != 1 {
		t.Fatalf("reversal journals = %d, want 1", n)
	}
	if _, err := runs.ReversePayrollRun(approver, payrolltypes.ReversePayrollRunRequest{PayrollRunID: started.PayrollRunID, Reason: "again"}); err == nil {
		t.Fatal("a reversed run was reversed twice")
	}
	got := events(started.PayrollRunID)
	for _, name := range []string{"payroll_run.created", "payroll_run.calculated", "payroll_run.submitted", "payroll_run.approved", "payroll_run.reversed"} {
		if got[name] != 1 {
			t.Fatalf("events = %v: want one %s", got, name)
		}
	}

	// A rejected run is sent back: cancelled with the reason, period free.
	rerun, err := calc.ProcessPayroll(runner, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30"})
	if err != nil || rerun.Status != "calculated" {
		t.Fatalf("re-running the reversed period = %+v, %v", rerun, err)
	}
	pending, err := runs.SubmitPayrollRun(runner, payrolltypes.PayrollRunRequest{PayrollRunID: rerun.PayrollRunID})
	if err != nil || pending.Status != "pending" {
		t.Fatalf("submit = %+v, %v", pending, err)
	}
	decide(pending.ApprovalRequestID, approvalchain.StatusRejected, "hours missing")
	if runStatus(rerun.PayrollRunID) != "cancelled" {
		t.Fatal("a rejected run was not sent back")
	}
	var notes string
	_ = pool.QueryRow(ctx, `SELECT COALESCE(notes, '') FROM payroll_runs WHERE id = $1`, rerun.PayrollRunID).Scan(&notes)
	if !strings.Contains(notes, "hours missing") {
		t.Fatalf("notes = %q, want the approver's reason", notes)
	}
	if n := count(`SELECT count(*) FROM journals WHERE company_id = $1 AND dedupe_key = $2`, companyID, "payroll-run:"+rerun.PayrollRunID); n != 0 {
		t.Fatalf("a rejected run posted %d journals", n)
	}
	if got := events(rerun.PayrollRunID); got["payroll_run.cancelled"] != 1 {
		t.Fatalf("events = %v: want payroll_run.cancelled", got)
	}
}
