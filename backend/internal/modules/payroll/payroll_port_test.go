package payroll

import (
	"context"
	"math"
	"testing"

	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubFinancePostPort struct{ plugincaps.FinancePostPort }

func (stubFinancePostPort) PostJournalEntry(_ context.Context, _ plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-payroll"}, nil
}

func (stubFinancePostPort) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func TestPayrollRunPort_ApprovePayrollRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("PayrollRun", map[string]any{
		"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": "calculated", "created_by_id": "runner-1",
	})
	mock.Seed("Payslip", map[string]any{
		"id": "slip-1", "tenant_id": "t1", "company_id": "c1",
		"payroll_run_id": "run-1", "gross_pay": 1500.0, "net_pay": 1500.0, "status": "draft",
	})

	// The port is built before finance registers its capability, as at boot.
	reg := pluginkit.NewServiceRegistry()
	port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg, TxMgr: payrollTestTxManager{}}))
	reg.Register(plugincaps.CapFinancePost, stubFinancePostPort{})

	res, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Processed || res.PayslipCount != 1 || res.TotalNetPay != 1500 || res.JournalEntryID != "je-payroll" {
		t.Fatalf("res=%+v", res)
	}
}

func TestPayrollRunPort_Validation(t *testing.T) {
	port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{}))
	if _, err := port.ApprovePayrollRun(context.Background(), payrolltypes.PayrollRunRequest{}); err == nil {
		t.Fatal("expected validation error")
	}
}

type recordingFinancePostPort struct {
	stubFinancePostPort
	requests []plugincaps.JournalEntryRequest
}

func (f *recordingFinancePostPort) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	f.requests = append(f.requests, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-payroll"}, nil
}

func newPayrollPortFixture(t *testing.T, runStatus string, slips ...map[string]any) (*testutil.MockEntityRepository, *recordingFinancePostPort, payrollservice.RunActions) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("PayrollRun", map[string]any{
		"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": runStatus, "created_by_id": "runner-1",
		"run_number": "PR-2026-09", "pay_date": "2026-09-30", "total_net": 99999.0, "currency": "USD",
	})
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	for _, slip := range slips {
		base := map[string]any{"tenant_id": "t1", "company_id": "c1", "payroll_run_id": "run-1"}
		for k, v := range slip {
			base[k] = v
		}
		mock.Seed("Payslip", base)
	}
	// Built before the capabilities are registered, as at boot: the port
	// resolves them when a run action runs.
	reg := pluginkit.NewServiceRegistry()
	port := NewPayrollRunPort(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg, TxMgr: payrollTestTxManager{}}))
	finance := &recordingFinancePostPort{}
	reg.Register(plugincaps.CapFinancePost, finance)
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return mock, finance, port
}

func TestPayrollRunPort_JournalsGrossWithholdingsAndNetPayable(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0},
		map[string]any{"id": "slip-2", "status": "draft", "gross_pay": 3000.0, "total_deductions": 0.0, "tax_amount": 100.0, "net_pay": 2900.0},
		map[string]any{"id": "slip-3", "status": "cancelled", "gross_pay": 9000.0, "net_pay": 9000.0},
	)
	res, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.PayslipCount != 2 || res.TotalNetPay != 7250 {
		t.Fatalf("cancelled payslip was paid or totals wrong: %+v", res)
	}
	if len(finance.requests) != 1 {
		t.Fatalf("expected one journal, got %d", len(finance.requests))
	}
	want := map[string][2]float64{
		"payroll_expense":            {8000, 0},
		"payroll_tax_payable":        {0, 500},
		"payroll_deductions_payable": {0, 250},
		"payroll_payable":            {0, 7250},
	}
	var debit, credit float64
	for _, line := range finance.requests[0].Lines {
		w, ok := want[line.AccountID]
		if !ok || w[0] != line.Debit || w[1] != line.Credit {
			t.Fatalf("unexpected journal line %+v", line)
		}
		if line.AccountID == "cash_payroll" {
			t.Fatal("processing a run must not credit cash")
		}
		debit += line.Debit
		credit += line.Credit
		delete(want, line.AccountID)
	}
	if len(want) != 0 || debit != credit {
		t.Fatalf("journal incomplete or unbalanced: missing=%v debit=%v credit=%v", want, debit, credit)
	}
	run, _ := mock.Get(ctx, "PayrollRun", "run-1")
	if run["status"] != "approved" || run["approved_by"] != "approver-1" || run["total_net"] != 7250.0 || run["total_gross"] != 8000.0 {
		t.Fatalf("run header not derived from paid payslips: %v", run)
	}
	cancelled, _ := mock.Get(ctx, "Payslip", "slip-3")
	if cancelled["status"] != "cancelled" {
		t.Fatalf("cancelled payslip was finalized: %v", cancelled)
	}
}

func TestPayrollRunPort_OnlyCalculatedRunsApprove(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	for _, status := range []string{"", "processing", "approved", "paid", "cancelled", "error"} {
		_, finance, port := newPayrollPortFixture(t, status, map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
		if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
			t.Fatalf("status %q processed", status)
		}
		if len(finance.requests) != 0 {
			t.Fatalf("status %q posted a journal", status)
		}
	}
}

func TestPayrollRunPort_EmptyRunIsRefused(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	_, finance, port := newPayrollPortFixture(t, "calculated")
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
		t.Fatal("a run with no payslips was approved")
	}
	if len(finance.requests) != 0 {
		t.Fatal("journal posted for an empty run")
	}
}

func TestPayrollRunPort_RejectsInconsistentPayslip(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	_, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "tax_amount": 400.0, "net_pay": 4900.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
		t.Fatal("inconsistent payslip was journaled")
	}
	if len(finance.requests) != 0 {
		t.Fatal("journal posted for inconsistent payslip")
	}
}

func TestPayrollRunPort_RejectsOtherCompany(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	_, _, port := newPayrollPortFixture(t, "calculated", map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1", CompanyID: "c2"}); err == nil {
		t.Fatal("processed a run for a company outside the caller's scope")
	}
}

func TestPayrollRunPort_PayPayrollRunMovesNetPayFromPayableToBank(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0},
		map[string]any{"id": "slip-2", "status": "cancelled", "gross_pay": 9000.0, "net_pay": 9000.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	payer := port
	res, err := payer.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1", PaymentDate: "2026-10-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Paid || res.AlreadyPaid || res.TotalNetPay != 4350 || res.PayslipCount != 1 {
		t.Fatalf("res=%+v", res)
	}
	if len(finance.requests) != 2 {
		t.Fatalf("want accrual + payment journals, got %d", len(finance.requests))
	}
	pay := finance.requests[1]
	if pay.DedupeKey != "payroll-payment:run-1" || pay.Date.Format("2006-01-02") != "2026-10-01" || len(pay.Lines) != 2 {
		t.Fatalf("payment journal=%+v", pay)
	}
	if l := pay.Lines[0]; l.AccountID != "payroll_payable" || l.Debit != 4350 || l.Credit != 0 {
		t.Fatalf("debit line=%+v", l)
	}
	if l := pay.Lines[1]; l.AccountID != "cash_payroll" || l.Credit != 4350 || l.Debit != 0 {
		t.Fatalf("credit line=%+v", l)
	}
	run, _ := mock.Get(ctx, "PayrollRun", "run-1")
	slip, _ := mock.Get(ctx, "Payslip", "slip-1")
	cancelled, _ := mock.Get(ctx, "Payslip", "slip-2")
	if run["status"] != "paid" || slip["status"] != "paid" || cancelled["status"] != "cancelled" {
		t.Fatalf("run=%v slip=%v cancelled=%v", run["status"], slip["status"], cancelled["status"])
	}

	again, err := payer.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1"})
	if err != nil || !again.AlreadyPaid || again.JournalEntryID != res.JournalEntryID || len(finance.requests) != 2 {
		t.Fatalf("second payment must be a no-op: res=%+v err=%v journals=%d", again, err, len(finance.requests))
	}
}

func TestPayrollRunPort_PayReplayMatchesRecordedDateAndAccount(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0},
	)
	mock.Seed("Account",
		map[string]any{"id": "bank-primary", "tenant_id": "t1", "company_id": "c1", "account_code": "1001", "account_type": "asset", "account_subtype": "bank", "is_active": true},
		map[string]any{"id": "bank-other", "tenant_id": "t1", "company_id": "c1", "account_code": "1002", "account_type": "asset", "account_subtype": "bank", "is_active": true},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	req := payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1", PaymentDate: "2026-10-01", PaymentAccountID: "bank-primary"}
	first, err := port.PayPayrollRun(ctx, req)
	if err != nil || !first.Paid || first.AlreadyPaid {
		t.Fatalf("first payment = %+v, %v", first, err)
	}
	_, err = mock.Update(ctx, "Account", "bank-primary", map[string]any{"is_active": false})
	if err != nil {
		t.Fatal(err)
	}
	req.PaymentAccountID = "1001"
	again, err := port.PayPayrollRun(ctx, req)
	if err != nil || !again.AlreadyPaid || again.JournalEntryID != first.JournalEntryID {
		t.Fatalf("retry by equivalent account code = %+v, %v", again, err)
	}
	req.PaymentAccountID = "1002"
	if _, err := port.PayPayrollRun(ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("changed account = %v, want conflict", err)
	}
	req.PaymentAccountID, req.PaymentDate = "bank-primary", "2026-10-02"
	if _, err := port.PayPayrollRun(ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("changed payment date = %v, want conflict", err)
	}
	if len(finance.requests) != 2 {
		t.Fatalf("want one accrual and one payment, got %d journals", len(finance.requests))
	}
}

func TestPayrollRunPort_LegacyPaidRunDoesNotConfirmUnknownDetails(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, finance, port := newPayrollPortFixture(t, "paid")
	req := payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1"}
	if result, err := port.PayPayrollRun(ctx, req); err != nil || !result.AlreadyPaid {
		t.Fatalf("legacy read-back = %+v, %v", result, err)
	}
	req.PaymentDate = "2026-10-01"
	if _, err := port.PayPayrollRun(ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("explicit retry without historical evidence = %v, want conflict", err)
	}
	if len(finance.requests) != 0 {
		t.Fatalf("legacy already-paid run posted another journal")
	}
}

func TestPayrollRunPort_PayPayrollRunRejectsInvalidStoredTotal(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	for _, tc := range []struct {
		name   string
		status string
		total  any
	}{
		{"approved NaN", "approved", math.NaN()},
		{"approved negative", "approved", -1.0},
		{"paid malformed", "paid", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slipStatus := "finalized"
			if tc.status == "paid" {
				slipStatus = "paid"
			}
			mock, finance, port := newPayrollPortFixture(t, tc.status,
				map[string]any{"id": "slip-1", "status": slipStatus, "gross_pay": 100.0, "total_deductions": 100.0, "net_pay": 0.0},
			)
			if _, err := mock.Update(ctx, "PayrollRun", "run-1", map[string]any{"total_net": tc.total}); err != nil {
				t.Fatal(err)
			}
			if _, err := port.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
				t.Fatal("invalid run total accepted")
			}
			run, _ := mock.Get(ctx, "PayrollRun", "run-1")
			slip, _ := mock.Get(ctx, "Payslip", "slip-1")
			if run["status"] != tc.status || slip["status"] != slipStatus || len(finance.requests) != 0 {
				t.Fatalf("payment changed invalid run: run=%v slip=%v journals=%d", run["status"], slip["status"], len(finance.requests))
			}
		})
	}
}

func TestPayrollRunPort_PayPayrollRunRejectsUnprocessedRuns(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	for _, status := range []string{"", "processing", "calculated", "cancelled", "error"} {
		_, finance, port := newPayrollPortFixture(t, status, map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
		if _, err := port.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
			t.Fatalf("status %q: expected rejection", status)
		}
		if len(finance.requests) != 0 {
			t.Fatalf("status %q: journal posted", status)
		}
	}
	_, _, port := newPayrollPortFixture(t, "approved", map[string]any{"id": "slip-1", "status": "finalized", "gross_pay": 100.0, "net_pay": 100.0})
	if _, err := port.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1", PaymentDate: "10/01/2026"}); err == nil {
		t.Fatal("bad payment_date accepted")
	}
}

func TestPayrollRunPort_StarterCannotApproveOwnRun(t *testing.T) {
	for _, role := range []string{"manager", "owner"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "runner-1", Role: role})
		mock, finance, port := newPayrollPortFixture(t, "calculated", map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
		// No approver counter is registered: an owner is refused too (fail closed).
		if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
			t.Fatalf("%s approved their own payroll run", role)
		}
		run, _ := mock.Get(ctx, "PayrollRun", "run-1")
		if run["status"] != "calculated" || len(finance.requests) != 0 {
			t.Fatalf("%s: self-approval changed the run: %v journals=%d", role, run, len(finance.requests))
		}
	}
}

func TestPayrollRunPort_ApprovalNeedsSignedInUser(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, _, port := newPayrollPortFixture(t, "calculated", map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
		t.Fatal("approved without a user")
	}
}

func TestPayrollRunPort_CancelPayrollRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	for _, status := range []string{"processing", "calculated", "error"} {
		mock, _, port := newPayrollPortFixture(t, status, map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
		res, err := port.CancelPayrollRun(ctx, payrolltypes.CancelPayrollRunRequest{PayrollRunID: "run-1"})
		if err != nil || !res.Cancelled || res.AlreadyCancelled {
			t.Fatalf("%s: res=%+v err=%v", status, res, err)
		}
		run, _ := mock.Get(ctx, "PayrollRun", "run-1")
		slip, _ := mock.Get(ctx, "Payslip", "slip-1")
		if run["status"] != "cancelled" || slip["status"] != "cancelled" {
			t.Fatalf("%s: run=%v slip=%v", status, run["status"], slip["status"])
		}
		again, err := port.CancelPayrollRun(ctx, payrolltypes.CancelPayrollRunRequest{PayrollRunID: "run-1"})
		if err != nil || !again.AlreadyCancelled {
			t.Fatalf("%s: second cancel res=%+v err=%v", status, again, err)
		}
	}
	for _, status := range []string{"approved", "paid"} {
		_, _, port := newPayrollPortFixture(t, status, map[string]any{"id": "slip-1", "status": "finalized", "gross_pay": 100.0, "net_pay": 100.0})
		if _, err := port.CancelPayrollRun(ctx, payrolltypes.CancelPayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
			t.Fatalf("%s run was cancelled", status)
		}
	}
}

func TestPayrollRunPort_PostsEmployerBenefitContributions(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		// 150 deductions: 100 pre-tax + 30 post-tax benefit contributions and
		// a 20 other deduction.
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 4000.0, "total_deductions": 150.0, "tax_amount": 385.0, "net_pay": 3465.0,
			"benefit_deduction_pre_tax": 100.0, "benefit_deduction_post_tax": 30.0, "employer_benefit_contribution": 400.0},
		map[string]any{"id": "slip-2", "status": "draft", "gross_pay": 1000.0, "net_pay": 1000.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	var debit, credit float64
	byAccount := map[string][2]float64{}
	for _, l := range finance.requests[0].Lines {
		debit += l.Debit
		credit += l.Credit
		byAccount[l.AccountID] = [2]float64{byAccount[l.AccountID][0] + l.Debit, byAccount[l.AccountID][1] + l.Credit}
	}
	want := map[string][2]float64{
		"payroll_expense":            {5000, 0},
		"benefits_expense":           {400, 0},
		"payroll_tax_payable":        {0, 385},
		"payroll_deductions_payable": {0, 20},
		"benefits_payable":           {0, 530},
		"payroll_payable":            {0, 4465},
	}
	if debit != credit || len(byAccount) != len(want) {
		t.Fatalf("journal lines = %+v", finance.requests[0].Lines)
	}
	for account, amounts := range want {
		if byAccount[account] != amounts {
			t.Fatalf("%s = %v, want %v (lines %+v)", account, byAccount[account], amounts, finance.requests[0].Lines)
		}
	}
	run, _ := mock.Get(ctx, "PayrollRun", "run-1")
	if run["total_employer_benefits"] != 400.0 {
		t.Fatalf("run = %v", run)
	}
}

func TestPayrollRunPort_ApproveRejectsBenefitsAboveDeductions(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	_, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 1000.0, "total_deductions": 50.0, "net_pay": 950.0, "benefit_deduction_pre_tax": 80.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil || len(finance.requests) != 0 {
		t.Fatalf("approved a payslip whose benefit contributions exceed its deductions: err=%v journals=%d", err, len(finance.requests))
	}
}

func TestPayrollRunPort_PayPayrollRunPaymentAccount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	const bankID = "5b0b4c1e-2f6a-4d3e-9a1b-000000001010"
	accounts := []map[string]any{
		{"id": bankID, "account_code": "1010", "account_type": "asset", "account_subtype": "bank", "is_active": true},
		{"id": "5b0b4c1e-2f6a-4d3e-9a1b-000000004000", "account_code": "4000", "account_type": "revenue", "account_subtype": "sales_revenue", "is_active": true},
		{"id": "5b0b4c1e-2f6a-4d3e-9a1b-000000001020", "account_code": "1020", "account_type": "asset", "account_subtype": "bank", "is_active": false},
	}
	for _, tc := range []struct {
		ref, wantAccount string
	}{
		{"1010", bankID},
		{bankID, bankID},
		{"4000", ""},
		{"1020", ""},
		{"9999", ""},
		{"5b0b4c1e-2f6a-4d3e-9a1b-00000000ffff", ""},
	} {
		mock, finance, port := newPayrollPortFixture(t, "calculated",
			map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 100.0, "net_pay": 100.0})
		for _, a := range accounts {
			row := map[string]any{"tenant_id": "t1", "company_id": "c1"}
			for k, v := range a {
				row[k] = v
			}
			mock.Seed("Account", row)
		}
		if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
			t.Fatal(err)
		}
		_, err := port.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1", PaymentAccountID: tc.ref})
		if tc.wantAccount == "" {
			if err == nil || len(finance.requests) != 1 {
				t.Fatalf("%s: paid from an account that is not an active cash/bank account (err=%v)", tc.ref, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
		if got := finance.requests[1].Lines[1].AccountID; got != tc.wantAccount {
			t.Fatalf("%s: paid from %q, want %q", tc.ref, got, tc.wantAccount)
		}
	}
}

func TestPayrollRunPort_ZeroNetRunReplayWithPaymentID(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-zero", "status": "draft", "gross_pay": 100.0, "total_deductions": 100.0, "net_pay": 0.0},
	)
	mock.Seed("PayrollRun", map[string]any{
		"id": "run-1", "tenant_id": "t1", "company_id": "c1", "run_number": "PR-ZERO", "status": "calculated",
		"total_gross": 100.0, "total_deductions": 100.0, "total_tax": 0.0, "total_net": 0.0,
		"employee_count": 1, "created_by_id": "runner-1", "period_start": "2026-10-01", "period_end": "2026-10-31", "pay_date": "2026-10-01",
	})
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	req := payrolltypes.PayPayrollRunRequest{
		PayrollRunID: "run-1",
		PaymentID:    "11111111-1111-4111-8111-111111111111",
		PaymentDate:  "2026-10-01",
	}
	first, err := port.PayPayrollRun(ctx, req)
	if err != nil || !first.Paid || first.TotalNetPay != 0 {
		t.Fatalf("first zero-net pay = %+v, err=%v", first, err)
	}
	replay, err := port.PayPayrollRun(ctx, req)
	if err != nil || !replay.Paid || !replay.AlreadyPaid || replay.TotalNetPay != 0 {
		t.Fatalf("zero-net retry with payment_id = %+v, err=%v", replay, err)
	}
	req.PaymentDate = "2026-10-02"
	if _, err := port.PayPayrollRun(ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("zero-net retry with mismatched payment_date = %v, want Conflict", err)
	}
	if len(finance.requests) != 1 {
		t.Fatalf("journals posted = %d, want 1 (accrual only)", len(finance.requests))
	}
}

func TestReversePayrollRun_RejectsReversalDateBeforeBookingDate(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	_, _, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 0.0, "tax_amount": 0.0, "net_pay": 5000.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	_, err := port.ReversePayrollRun(ctx, payrolltypes.ReversePayrollRunRequest{
		PayrollRunID: "run-1",
		Reason:       "Too early",
		ReversalDate: "2026-09-01",
	})
	if err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("reversal before booking date err = %v, want validation error", err)
	}
}
