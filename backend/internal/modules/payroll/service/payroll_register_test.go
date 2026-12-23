package service

import (
	"context"
	"strings"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
)

func TestBuildRegisterChecksItself(t *testing.T) {
	run := types.PayrollRegisterRun{ID: "r1", RunNumber: "PR-1", PeriodEnd: "2026-06-30"}
	slip := func(id, who string, gross, tax, deductions float64) registerSlip {
		a := payrollAmounts{gross: gross, tax: tax, deductions: deductions, net: gross - tax - deductions, decimals: 2}
		return registerSlip{id: id, row: types.PayrollRegisterEmployee{EmployeeID: who, EmployeeName: who}, amounts: a, taxable: gross, run: run,
			runTotals: payrollAmounts{gross: 1500, tax: 100, deductions: 50, net: 1350, decimals: 2}}
	}
	slips := []registerSlip{slip("a1", "Ana", 1000, 100, 50), slip("a2", "Ana", 500, 0, 0)}
	lines := registerLines{
		"a1": {newRegisterLine("base", "", "Base pay", "", 900), newRegisterLine("earning", "c1", "Housing", "", 150),
			newRegisterLine("unpaid_leave", "", "Unpaid leave", "", 50), newRegisterLine("deduction", "c2", "Insurance", "social_insurance", 50)},
		"a2": {newRegisterLine("earning", "", "Bonus", "", 500)},
	}
	got := buildRegister(slips, lines, "USD")
	if len(got.Differences) != 0 {
		t.Fatalf("differences = %v", got.Differences)
	}
	if len(got.Employees) != 1 || got.Employees[0].Payslips != 2 || got.Employees[0].Totals.Gross != 1500 || got.Totals.Net != 1350 {
		t.Fatalf("employees = %+v, totals %+v", got.Employees, got.Totals)
	}
	var keys []string
	for _, c := range got.Columns {
		keys = append(keys, c.Key)
	}
	if want := "base earning:c1 earning unpaid_leave deduction:c2"; strings.Join(keys, " ") != want {
		t.Fatalf("columns = %v, want %s", keys, want)
	}
	if got.Owed["income_tax"] != 100 || got.Owed["deductions"] != 50 || len(got.Statutory) != 1 || got.Statutory[0].Employee != 50 {
		t.Fatalf("owed = %v, statutory = %+v", got.Owed, got.Statutory)
	}
	if m := strings.Join(got.Employees[0].Missing, " "); m != "social_security_number tax_id" {
		t.Fatalf("missing = %q", m)
	}

	// A payslip gone from the run, and one without its lines, are both named.
	got = buildRegister(slips[:1], registerLines{}, "USD")
	if len(got.Differences) != 2 || !strings.Contains(strings.Join(got.Differences, " "), "PR-1 says gross pay of 1500.00, and its payslips add up to 1000.00.") {
		t.Fatalf("differences = %v", got.Differences)
	}
}

func TestStatutoryCodeOfComponent(t *testing.T) {
	component := func(kind, code any) map[string]any {
		return map[string]any{"name": "Fund", "component_type": kind, "calculation_type": "fixed", "amount": 10, "statutory_code": code}
	}
	fund := component("deduction", " Social_Insurance ")
	if err := NormalizeSalaryComponentCreate(context.Background(), fund); err != nil || fund["statutory_code"] != "social_insurance" || fund["deduct_before_tax"] != true {
		t.Fatalf("social insurance deduction: %v, %v", err, fund)
	}
	pension := component("employer_contribution", "pension")
	if err := NormalizeSalaryComponentCreate(context.Background(), pension); err != nil || pension["deduct_before_tax"] == true {
		t.Fatalf("employer pension: %v, %v", err, pension)
	}
	blank := component("earning", "")
	if err := NormalizeSalaryComponentCreate(context.Background(), blank); err != nil || blank["statutory_code"] != nil {
		t.Fatalf("blank code: %v, %v", err, blank)
	}
	for _, bad := range []map[string]any{component("earning", "pension"), component("deduction", "gosi")} {
		if err := NormalizeSalaryComponentCreate(context.Background(), bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	if err := NormalizeSalaryComponentUpdate(context.Background(), map[string]any{"statutory_code": "nope"}); err == nil {
		t.Error("an update accepted an unknown code")
	}
	if err := refuseStatutoryEarning(map[string]any{"component_type": "earning", "statutory_code": "pension"}); err == nil {
		t.Error("a merged earning kept its code")
	}
}
