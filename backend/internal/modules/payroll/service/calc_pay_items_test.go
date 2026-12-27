package service

import (
	"context"
	"strings"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
)

func itemsFor(id string, items ...payItem) map[string][]payItem {
	return map[string][]payItem{id: items}
}

func earningItem(name string, amount float64, taxable bool) payItem {
	return payItem{id: name, name: name, earning: true, taxable: taxable, amount: amount, booksTo: types.PayItemBooksToExpense}
}

func deductionItem(name string, amount float64, booksTo string) payItem {
	return payItem{id: name, name: name, amount: amount, booksTo: booksTo}
}

// lineAmounts are a payslip's lines by name.
func lineAmounts(p types.PayslipPreviewDTO) map[string]float64 {
	out := map[string]float64{}
	for _, l := range p.Lines {
		out[l.Name] = l.Amount
	}
	return out
}

func TestPayItems_BonusIsTaxedOnTopOfTheYear(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 2500.0, "employment_status": "active"}}
	in := payrollInputs{decimals: 2, taxBrackets: testBrackets, payItems: itemsFor("e1", earningItem("Bonus", 20000, true), earningItem("Expense refund", 300, false))}
	previews, _ := mustPreviews(t, emps, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	p := previews[0]
	// 30,000 a year of salary owes 1,500 (125 a month); the 20,000 bonus on top
	// of it is 15,000 at 15% and 5,000 at 20% = 3,250, once.
	if p.Tax != 3375 || p.Gross != 22800 || p.Net != 19425 || p.TaxablePay != 22500 || p.OneOffTaxable != 20000 || p.Earnings != 20300 {
		t.Fatalf("payslip = %+v", p)
	}
	if len(p.PayItems) != 2 || lineAmounts(p)["Bonus"] != 20000 {
		t.Fatalf("items = %+v lines %+v", p.PayItems, p.Lines)
	}
	// The next month owes only its own 125: the bonus tax is settled.
	in.payItems = nil
	in.ytd = map[string]yearToDate{"e1": {taxable: 22500, oneOff: 20000, tax: 3375, from: day(2026, 6, 1), to: day(2026, 6, 30)}}
	next, _ := mustPreviews(t, emps, nil, in, mustPeriod(t, "2026-07-01", "2026-07-31"))
	if next[0].Tax != 125 {
		t.Fatalf("next month's tax = %v, want 125", next[0].Tax)
	}
}

func TestPayItems_DeductionsTakeNoMoreThanThePay(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 1000.0, "employment_status": "active"}}
	in := payrollInputs{decimals: 2, payItems: itemsFor("e1",
		deductionItem("Till shortage", 400, types.PayItemBooksToExpense),
		deductionItem("Loan", 700, types.PayItemBooksToAdvance),
		deductionItem("Court order", 50, types.PayItemBooksToWithheld),
	)}
	previews, _ := mustPreviews(t, emps, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	p := previews[0]
	if p.Net != 0 || p.Deductions != 1000 || p.CostRecovered != 400 || p.AdvanceRecovered != 600 {
		t.Fatalf("payslip = %+v", p)
	}
	if len(p.PayItems) != 2 || p.PayItems[1].Amount != 600 || p.PayItems[1].Full != 700 {
		t.Fatalf("takes = %+v", p.PayItems)
	}
	note := carriedSummary(previews)
	if !strings.Contains(note, "Loan 100.00") || !strings.Contains(note, "Court order 50.00") {
		t.Fatalf("note = %q", note)
	}
}

// A deduction taken before tax lowers the tax, and never leaves taxable pay
// below zero.
func TestPayItems_DeductionBeforeTaxLowersTheTax(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active"}}
	penalty := deductionItem("Absence", 1000, types.PayItemBooksToExpense)
	penalty.taxable = true
	in := payrollInputs{decimals: 2, taxBrackets: testBrackets, payItems: itemsFor("e1", penalty)}
	previews, _ := mustPreviews(t, emps, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	// 48,000 a year owes 4,350; 47,000 owes 4,150: 200 less this month.
	if p := previews[0]; p.Tax != 162.5 || p.Net != 2837.5 || p.TaxablePay != 3000 {
		t.Fatalf("payslip = %+v", p)
	}
}

func TestPayItems_OffCycleRunPaysItemsOnly(t *testing.T) {
	emps := []map[string]any{
		{"id": "e1", "salary": 2500.0, "employment_status": "active"},
		{"id": "e2", "salary": 2500.0, "employment_status": "active"},
		{"id": "gone", "salary": 2500.0, "employment_status": "terminated", "termination_date": "2026-01-31"},
		{"id": "owes", "salary": 2500.0, "employment_status": "active"},
	}
	comps := []map[string]any{{"id": "c", "name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 100.0, "is_active": true}}
	in := payrollInputs{decimals: 2, taxBrackets: testBrackets, itemsOnly: true, payItems: map[string][]payItem{
		"e1":   {earningItem("Eid bonus", 1000, true)},
		"gone": {earningItem("Commission", 200, true)},
		"owes": {deductionItem("Uniform", 50, types.PayItemBooksToExpense)},
	}, ytd: map[string]yearToDate{"e1": {taxable: 12500, tax: 625, from: day(2026, 1, 1), to: day(2026, 5, 31)}}}
	previews, skipped := mustPreviews(t, emps, comps, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if len(previews) != 2 || len(skipped) != 1 || skipped[0].EmployeeID != "owes" {
		t.Fatalf("previews = %+v skipped = %+v", previews, skipped)
	}
	p := previews[0]
	// The year's salary so far runs at 30,000: the bonus owes 15%.
	if p.EmployeeID != "e1" || p.Base != 0 || p.Gross != 1000 || p.Tax != 150 || p.Net != 850 || len(p.Lines) != 2 {
		t.Fatalf("bonus payslip = %+v", p)
	}
	if left := previews[1]; left.EmployeeID != "gone" || left.Net != 200 {
		t.Fatalf("former employee's payslip = %+v", left)
	}
}

func TestPayItems_SalaryPaidByAnotherRunIsNotPaidTwice(t *testing.T) {
	emps := []map[string]any{
		{"id": "sal", "salary": 3000.0, "employment_status": "terminated", "termination_date": "2026-06-10"},
		{"id": "hour", "salary_type": "hourly", "hourly_rate": 20.0, "employment_status": "terminated", "termination_date": "2026-06-10"},
	}
	comps := []map[string]any{{"id": "c", "name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 100.0, "is_active": true}}
	in := payrollInputs{decimals: 2, paidElsewhere: map[string]otherSalary{"sal": {run: "FP-2026-06"}, "hour": {run: "FP-2026-06"}},
		benefits: map[string][]benefitCharge{"hour": {{employee: 50, from: day(2026, 1, 1)}}},
		worked:   normalDays(map[string]float64{"hour": 8})}
	previews, skipped := mustPreviews(t, emps, comps, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if len(skipped) != 1 || skipped[0].Reason != "paid in FP-2026-06" {
		t.Fatalf("skipped = %+v", skipped)
	}
	if len(previews) != 1 || previews[0].Gross != 160 || previews[0].Net != 160 {
		t.Fatalf("late hours = %+v, want 8 hours and nothing else", previews)
	}
}

func TestEmployeeComponents_DatesShareThePeriod(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "e1", "salary": 3000.0, "employment_status": "active"}, {"id": "mid", "salary": 3000.0, "employment_status": "active", "hire_date": "2026-06-16"}}
	comps := []map[string]any{
		{"id": "old", "name": "Old allowance", "component_type": "earning", "calculation_type": "fixed", "amount": 300.0, "is_active": true, "ends_on": "2026-05-31"},
		{"id": "new", "name": "New allowance", "component_type": "earning", "calculation_type": "fixed", "amount": 300.0, "is_active": true, "starts_on": "2026-06-21"},
		{"id": "raise", "name": "Transport", "component_type": "earning", "calculation_type": "fixed", "amount": 600.0, "is_active": true},
		{"id": "pension", "name": "Pension", "component_type": "deduction", "calculation_type": "percentage", "rate": 10.0, "is_active": true, "starts_on": "2026-06-16"},
	}
	in := payrollInputs{decimals: 2, salaryAssignments: salaryAssignments{
		"e1": {"raise": {{"amount": 900.0, "starts_on": "2026-06-16"}}},
	}}
	previews, _ := mustPreviews(t, emps, comps, in, period)
	got := lineAmounts(previews[0])
	if _, paid := got["Old allowance"]; paid {
		t.Fatalf("an ended component was paid: %v", got)
	}
	// 10 of 30 days; 15 days at 600 and 15 at 900; 10% of half the base.
	if got["New allowance"] != 100 || got["Transport"] != 750 || got["Pension"] != 150 {
		t.Fatalf("lines = %v", got)
	}
	// Hired on the 16th: half a month at the component's own amount, and the
	// new allowance for 10 of their 15 days.
	got = lineAmounts(previews[1])
	if got["New allowance"] != 100 || got["Transport"] != 300 || got["Pension"] != 150 {
		t.Fatalf("mid-month hire = %v", got)
	}
	bad := map[string]any{"name": "X", "starts_on": "2026-06-30", "ends_on": "2026-06-01"}
	if err := NormalizeSalaryComponentCreate(context.Background(), bad); err == nil {
		t.Fatal("a component that ends before it starts was accepted")
	}
}

func TestNormalizeRunType(t *testing.T) {
	for _, tc := range []struct {
		req  types.ProcessPayrollRequest
		want string
	}{
		{types.ProcessPayrollRequest{}, types.RunTypeRegular},
		{types.ProcessPayrollRequest{EmployeeIDs: []string{"e1"}}, ""},
		{types.ProcessPayrollRequest{RunType: "off_cycle"}, types.RunTypeOffCycle},
		{types.ProcessPayrollRequest{RunType: "Final", EmployeeIDs: []string{" e1 ", "e1"}}, types.RunTypeFinal},
		{types.ProcessPayrollRequest{RunType: "final"}, ""},
		{types.ProcessPayrollRequest{RunType: "bonus"}, ""},
	} {
		err := normalizeRunType(&tc.req)
		if (err == nil) != (tc.want != "") || (err == nil && tc.req.RunType != tc.want) || (tc.want == types.RunTypeFinal && len(tc.req.EmployeeIDs) != 1) {
			t.Fatalf("%+v: %v", tc.req, err)
		}
	}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "stays", "full_name": "Stays"}, {"id": "left", "termination_date": "2026-06-10"}}
	if _, err := chosenEmployees(emps, []string{"stays"}, types.RunTypeFinal, period); err == nil || !strings.Contains(err.Error(), "Stays") {
		t.Fatalf("final pay for someone still employed: %v", err)
	}
	if got, err := chosenEmployees(emps, []string{"left"}, types.RunTypeFinal, period); err != nil || len(got) != 1 {
		t.Fatalf("final pay = %v, %v", got, err)
	}
	if _, err := chosenEmployees(emps, []string{"nobody"}, types.RunTypeOffCycle, period); err == nil {
		t.Fatal("an unknown employee was accepted")
	}
}

func TestNormalizePayItem(t *testing.T) {
	ok := func() map[string]any {
		return map[string]any{"name": " Eid bonus ", "amount": "1000.50", "effective_date": "2026-06-10"}
	}
	item := ok()
	if err := normalizePayItem(item, 2); err != nil {
		t.Fatal(err)
	}
	if item["name"] != "Eid bonus" || item["kind"] != types.PayItemEarning || item["is_taxable"] != true || item["books_to"] != types.PayItemBooksToExpense || item["amount"] != 1000.5 {
		t.Fatalf("item = %v", item)
	}
	for name, change := range map[string]map[string]any{
		"no name":                {"name": " "},
		"zero":                   {"amount": 0},
		"half a piastre":         {"amount": 10.005},
		"no date":                {"effective_date": ""},
		"unknown kind":           {"kind": "gift"},
		"advance chosen by hand": {"kind": "deduction", "books_to": types.PayItemBooksToAdvance},
	} {
		item := ok()
		for k, v := range change {
			item[k] = v
		}
		if err := normalizePayItem(item, 2); err == nil {
			t.Errorf("%s was accepted: %v", name, item)
		}
	}
}
