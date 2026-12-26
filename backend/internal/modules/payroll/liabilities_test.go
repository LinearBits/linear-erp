package payroll

import (
	"context"
	"math"
	"testing"

	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestApprovalRejectsInvalidOutstandingLiability(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, _, port := newPayrollPortFixture(t, "calculated", map[string]any{
		"id": "slip-1", "status": "draft", "gross_pay": 100.0,
		"total_deductions": 0.0, "tax_amount": 10.0, "net_pay": 90.0,
	})
	mock.Seed(payrolltypes.EntityPayrollLiability, map[string]any{
		"id": "liability-1", "tenant_id": "t1", "company_id": "c1",
		"liability": "income_tax", "outstanding": math.NaN(),
	})
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
		t.Fatal("approved payroll despite invalid existing liability")
	}
	run, err := mock.Get(ctx, "PayrollRun", "run-1")
	if err != nil || run["status"] != "calculated" {
		t.Fatalf("invalid liability changed run: row=%v err=%v", run, err)
	}
}

// Approval adds what the run withheld to payroll's liabilities; remitting
// pays it over from the bank, once per remittance id, never more than owed.
func TestRemitPayrollLiability(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	const bankID = "5b0b4c1e-2f6a-4d3e-9a1b-000000001010"
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0,
			"benefit_deduction_post_tax": 50.0, "employer_benefit_contribution": 30.0},
	)
	mock.Seed("Account", map[string]any{"id": bankID, "tenant_id": "t1", "company_id": "c1", "account_code": "1010", "account_type": "asset", "account_subtype": "bank", "is_active": true})
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	owed := map[string]float64{}
	rows, _, _ := mock.List(ctx, payrolltypes.EntityPayrollLiability, map[string]any{}, 10, 0)
	for _, r := range rows {
		owed[r["liability"].(string)] = r["outstanding"].(float64)
	}
	if owed["income_tax"] != 400 || owed["deductions"] != 200 || owed["benefits"] != 80 {
		t.Fatalf("liabilities after approval = %v, want tax 400, deductions 200, benefits 80", owed)
	}

	req := payrolltypes.RemitPayrollLiabilityRequest{
		RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000001", Liability: "income_tax", Amount: 300,
		PaymentAccountID: "1010", PaymentDate: "2026-10-10", Reference: "ETA-2026-09",
	}
	res, err := port.RemitPayrollLiability(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outstanding != 100 || res.AlreadyRecorded {
		t.Fatalf("remittance = %+v, want 100 still owed", res)
	}
	j := finance.requests[len(finance.requests)-1]
	if j.DedupeKey != "payroll-remittance:"+req.RemittanceID || j.Date.Format("2006-01-02") != "2026-10-10" ||
		j.Lines[0].AccountID != "payroll_tax_payable" || j.Lines[0].Debit != 300 || j.Lines[1].AccountID != bankID || j.Lines[1].Credit != 300 {
		t.Fatalf("remittance journal = %+v", j)
	}
	journals := len(finance.requests)
	again, err := port.RemitPayrollLiability(ctx, req)
	if err != nil || !again.AlreadyRecorded || again.Outstanding != 100 || len(finance.requests) != journals {
		t.Fatalf("retry = %+v (%v), want the recorded remittance and no new journal", again, err)
	}

	for name, bad := range map[string]payrolltypes.RemitPayrollLiabilityRequest{
		"more than owed":  {RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000002", Liability: "income_tax", Amount: 100.01, PaymentAccountID: "1010", PaymentDate: "2026-10-10", Reference: "x"},
		"no reference":    {RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000003", Liability: "income_tax", Amount: 10, PaymentAccountID: "1010", PaymentDate: "2026-10-10"},
		"unknown":         {RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000004", Liability: "pension", Amount: 10, PaymentAccountID: "1010", PaymentDate: "2026-10-10", Reference: "x"},
		"fraction":        {RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000005", Liability: "income_tax", Amount: 10.001, PaymentAccountID: "1010", PaymentDate: "2026-10-10", Reference: "x"},
		"no account":      {RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000006", Liability: "income_tax", Amount: 10, PaymentDate: "2026-10-10", Reference: "x"},
		"other liability": {RemittanceID: req.RemittanceID, Liability: "benefits", Amount: 300, PaymentAccountID: "1010", PaymentDate: "2026-10-10", Reference: "x"},
	} {
		if _, err := port.RemitPayrollLiability(ctx, bad); err == nil {
			t.Fatalf("%s: remittance accepted", name)
		}
	}
	if len(finance.requests) != journals {
		t.Fatalf("refused remittances posted journals")
	}
}

// Employer contributions are a cost on top of gross, owed to the authority.
func TestApprovalPostsEmployerContributions(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	mock, finance, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 4000.0, "total_deductions": 440.0, "tax_amount": 0.0, "net_pay": 3560.0, "employer_contributions": 750.0},
	)
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	lines := map[string][2]float64{}
	for _, l := range finance.requests[0].Lines {
		lines[l.AccountID] = [2]float64{l.Debit, l.Credit}
	}
	if lines["employer_contributions_expense"] != [2]float64{750, 0} || lines["employer_contributions_payable"] != [2]float64{0, 750} || lines["payroll_expense"] != [2]float64{4000, 0} {
		t.Fatalf("accrual lines = %v", lines)
	}
	rows, _, _ := mock.List(ctx, payrolltypes.EntityPayrollLiability, map[string]any{"liability": "employer_contributions"}, 10, 0)
	if len(rows) != 1 || rows[0]["outstanding"] != 750.0 {
		t.Fatalf("employer contributions owed = %v", rows)
	}
	run, _ := mock.Get(ctx, "PayrollRun", "run-1")
	if run["total_employer_contributions"] != 750.0 {
		t.Fatalf("run header = %v", run)
	}
}

// Reversing an approved, unpaid run mirrors its accrual, takes its
// withholdings back and frees its period; a remitted or paid run is not
// reversed.
func TestReversePayrollRun(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	const bankID = "5b0b4c1e-2f6a-4d3e-9a1b-000000001010"
	fixture := func() (payrollservice.RunActions, *recordingFinancePostPort, func(string) map[string]any) {
		mock, finance, port := newPayrollPortFixture(t, "calculated",
			map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0},
		)
		mock.Seed("Account", map[string]any{"id": bankID, "tenant_id": "t1", "company_id": "c1", "account_code": "1010", "account_type": "asset", "account_subtype": "bank", "is_active": true})
		if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
			t.Fatal(err)
		}
		get := func(entity string) map[string]any {
			id := map[string]string{"PayrollRun": "run-1", "Payslip": "slip-1"}[entity]
			row, _ := mock.Get(ctx, entity, id)
			return row
		}
		return port, finance, get
	}
	req := payrolltypes.ReversePayrollRunRequest{PayrollRunID: "run-1", Reason: "wrong allowance", ReversalDate: "2026-10-02"}

	port, finance, get := fixture()
	if _, err := port.ReversePayrollRun(ctx, payrolltypes.ReversePayrollRunRequest{PayrollRunID: "run-1"}); err == nil {
		t.Fatal("reversed without a reason")
	}
	res, err := port.ReversePayrollRun(ctx, req)
	if err != nil || !res.Reversed || res.PayslipCount != 1 {
		t.Fatalf("reverse = %+v, %v", res, err)
	}
	accrual, reversal := finance.requests[0], finance.requests[1]
	if reversal.DedupeKey != "payroll-run-reversal:run-1" || reversal.Date.Format("2006-01-02") != "2026-10-02" || len(reversal.Lines) != len(accrual.Lines) {
		t.Fatalf("reversal journal = %+v", reversal)
	}
	for i, l := range reversal.Lines {
		if l.AccountID != accrual.Lines[i].AccountID || l.Debit != accrual.Lines[i].Credit || l.Credit != accrual.Lines[i].Debit {
			t.Fatalf("reversal line %d = %+v, accrual %+v", i, l, accrual.Lines[i])
		}
	}
	if get("PayrollRun")["status"] != "cancelled" || get("Payslip")["status"] != "cancelled" {
		t.Fatalf("run %v / payslip %v after reversal", get("PayrollRun")["status"], get("Payslip")["status"])
	}
	if _, err := port.ReversePayrollRun(ctx, req); err == nil {
		t.Fatal("reversed twice")
	}

	// Tax remitted meanwhile cannot be taken back.
	port, _, _ = fixture()
	if _, err := port.RemitPayrollLiability(ctx, payrolltypes.RemitPayrollLiabilityRequest{
		RemittanceID: "0b8e0a8e-6d7a-4c55-9c1e-3f1f00000010", Liability: "income_tax", Amount: 400,
		PaymentAccountID: "1010", PaymentDate: "2026-10-01", Reference: "ETA",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := port.ReversePayrollRun(ctx, req); err == nil {
		t.Fatal("reversed a run whose tax was remitted")
	}

	// A paid run is corrected by the next run.
	port, _, _ = fixture()
	if _, err := port.PayPayrollRun(ctx, payrolltypes.PayPayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := port.ReversePayrollRun(ctx, req); err == nil {
		t.Fatal("reversed a paid run")
	}
}

// The bank file pays each employee's net to their account; one without an
// account is listed apart.
func TestPayrollBankFile(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1", Role: "owner"})
	mock, _, port := newPayrollPortFixture(t, "calculated",
		map[string]any{"id": "slip-1", "employee_id": "e1", "employee_name": "Amal", "period_end": "2026-09-30", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0},
		map[string]any{"id": "slip-2", "employee_id": "e2", "employee_name": "Bassem", "period_end": "2026-09-30", "status": "draft", "gross_pay": 1000.0, "net_pay": 1000.0},
	)
	mock.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "bank_name": "NBE", "bank_account_number": "EG380019000500000000263180002"})
	mock.Seed("Employee", map[string]any{"id": "e2", "tenant_id": "t1", "company_id": "c1"})
	req := payrolltypes.PayrollBankFileRequest{PayrollRunID: "run-1"}
	if _, err := port.PayrollBankFile(ctx, req); err == nil {
		t.Fatal("bank file of a run not approved")
	}
	if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	file, err := port.PayrollBankFile(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Transfers) != 1 || file.Transfers[0].Amount != 4350 || file.Transfers[0].BankAccount == "" || file.Total != 4350 ||
		len(file.WithoutAccount) != 1 || file.WithoutAccount[0].EmployeeID != "e2" {
		t.Fatalf("bank file = %+v", file)
	}
}
