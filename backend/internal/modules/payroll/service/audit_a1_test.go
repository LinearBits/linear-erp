package service

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// egyptLikeBands is a progressive table with a 0% first band and an open top.
var egyptLikeBands = []TaxBracket{
	{UpTo: 40000, Rate: 0}, {UpTo: 55000, Rate: 0.10}, {UpTo: 70000, Rate: 0.15},
	{UpTo: 200000, Rate: 0.20}, {UpTo: 400000, Rate: 0.225}, {UpTo: math.MaxFloat64, Rate: 0.25},
}

// Income exactly on a band's upper bound is taxed wholly below it; the next
// unit is taxed at the next band's rate.
func TestComputeBracketTaxAtBandBoundaries(t *testing.T) {
	for _, tc := range []struct{ income, want float64 }{
		{-1, 0}, {0, 0}, {39999.99, 0}, {40000, 0}, {40000.01, 0.001},
		{55000, 1500}, {55000.01, 1500.0015}, {70000, 3750}, {70000.01, 3750.002},
		{200000, 29750}, {200000.01, 29750.00225}, {400000, 74750}, {400000.01, 74750.0025},
		{1000000, 224750},
	} {
		if got := computeBracketTax(tc.income, egyptLikeBands); math.Abs(got-tc.want) > 1e-6 {
			t.Errorf("tax on %.2f = %v, want %v", tc.income, got, tc.want)
		}
	}
}

// Whatever the salary, the days employed and the unpaid leave, every amount of
// a payslip is in whole minor units and its lines add up to its gross and net.
func TestPayslipLinesAlwaysSumToGrossAndNet(t *testing.T) {
	comps := []map[string]any{
		{"id": "t", "name": "Transport", "component_type": "earning", "calculation_type": "fixed", "amount": 500.0, "is_taxable": false, "is_active": true},
		{"id": "h", "name": "Housing", "component_type": "earning", "calculation_type": "percentage", "rate": 10.0, "is_taxable": true, "is_active": true},
		{"id": "si", "name": "Social insurance", "component_type": "deduction", "calculation_type": "percentage", "rate": 11.0, "max_base": 12600.0, "deduct_before_tax": true, "is_active": true},
		{"id": "u", "name": "Union", "component_type": "deduction", "calculation_type": "fixed", "amount": 33.33, "is_active": true},
		{"id": "er", "name": "Employer insurance", "component_type": "employer_contribution", "calculation_type": "percentage", "rate": 18.75, "is_active": true},
	}
	period := mustPeriod(t, "2026-10-01", "2026-10-31")
	for _, decimals := range []int{0, 2, 3} {
		var emps []map[string]any
		leave := approvedLeave{approved: map[string]map[time.Time]string{}, deducted: map[string]map[time.Time]deductedLeaveDay{}}
		for i := 0; i < 400; i++ {
			id := "e" + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26))
			emp := map[string]any{"id": id, "full_name": id, "employment_status": "active", "salary": 3000 + float64(i)*137.37}
			switch i % 4 {
			case 1:
				emp["hire_date"] = time.Date(2026, 10, 2+i%28, 0, 0, 0, 0, time.UTC)
			case 2:
				emp["termination_date"] = time.Date(2026, 10, 1+i%30, 0, 0, 0, 0, time.UTC)
			case 3:
				emp["salary_type"] = "annual"
				emp["salary"] = 36000 + float64(i)*1111.11
			}
			if i%5 == 0 {
				leave.approved[id] = map[time.Time]string{}
				for d := 0; d <= i%7; d++ {
					leave.approved[id][time.Date(2026, 10, 4+d, 0, 0, 0, 0, time.UTC)] = "lr"
				}
			}
			emps = append(emps, emp)
		}
		in := payrollInputs{
			decimals: decimals, taxBrackets: egyptLikeBands, unpaidLeave: leave,
			calendar: workCalendar{Weekend: defaultWeekend, Holidays: map[time.Time]bool{}},
		}
		previews, _ := mustPreviews(t, emps, comps, in, period)
		if len(previews) < 350 {
			t.Fatalf("decimals %d: only %d payslips", decimals, len(previews))
		}
		minor := func(v float64) int64 { return money.ToMinor(v, decimals) }
		for _, p := range previews {
			var gross, net int64
			for _, l := range p.Lines {
				if l.Amount != money.Round(l.Amount, decimals) {
					t.Fatalf("decimals %d, %s: line %q = %v is not in whole minor units", decimals, p.EmployeeID, l.Name, l.Amount)
				}
				switch l.Type {
				case "base", "earning", "unpaid_leave_refund":
					gross += minor(l.Amount)
					net += minor(l.Amount)
				case "unpaid_leave":
					gross -= minor(l.Amount)
					net -= minor(l.Amount)
				case "deduction", "benefit_pre_tax", "benefit_post_tax", "tax":
					net -= minor(l.Amount)
				}
			}
			if gross != minor(p.Gross) || net != minor(p.Net) {
				t.Fatalf("decimals %d, %s: lines give gross %d net %d, payslip says %d / %d (%+v)", decimals, p.EmployeeID, gross, net, minor(p.Gross), minor(p.Net), p.Lines)
			}
			if minor(p.Gross) != minor(p.Net)+minor(p.Deductions)+minor(p.Tax) {
				t.Fatalf("decimals %d, %s: gross %v != net %v + deductions %v + tax %v", decimals, p.EmployeeID, p.Gross, p.Net, p.Deductions, p.Tax)
			}
		}
	}
}

// A failed run's notes say why in words, without the error code an
// application error prints.
func TestFailureReasonDropsErrorCodes(t *testing.T) {
	wrapped := fmt.Errorf("load tax brackets: %w", apperr.Validation("the top tax bracket must have no upper limit"))
	if got := failureReason(wrapped); got != "the top tax bracket must have no upper limit" {
		t.Fatalf("reason = %q", got)
	}
	if got := failureReason(errors.New(`salary component "Housing" has a rate that is not a number (x)`)); got != `salary component "Housing" has a rate that is not a number (x)` {
		t.Fatalf("plain reason = %q", got)
	}
}
