package service

import (
	"math"
	"testing"
)

// A payslip is checked and totalled in the payroll currency's minor units:
// whole yen for JPY.
func TestPayslipAmountsFollowTheCurrency(t *testing.T) {
	slip := map[string]any{"id": "s", "gross_pay": 1000.0, "total_deductions": 100.4, "tax_amount": 0.0, "net_pay": 900.0}
	a, err := payslipAmounts(slip, 0)
	if err != nil || a.deductions != 100 {
		t.Fatalf("JPY payslip = %+v, %v; want deductions 100", a, err)
	}
	if _, err := payslipAmounts(slip, 2); err == nil {
		t.Fatal("in cents 900 + 100.40 is not 1000: the payslip must be refused")
	}
}

func TestPayslipAmountsRejectsInvalidStoredMoney(t *testing.T) {
	base := map[string]any{
		"id": "s", "gross_pay": 0.0, "total_deductions": 0.0, "tax_amount": 0.0, "net_pay": 0.0,
		"benefit_deduction_pre_tax": 0.0, "benefit_deduction_post_tax": 0.0,
		"employer_benefit_contribution": 0.0, "employer_contributions": 0.0,
	}
	for _, tc := range []struct {
		field string
		value any
	}{
		{"gross_pay", "unknown"},
		{"total_deductions", math.NaN()},
		{"tax_amount", math.Inf(1)},
		{"net_pay", nil},
		{"benefit_deduction_pre_tax", "unknown"},
		{"benefit_deduction_post_tax", math.NaN()},
		{"employer_benefit_contribution", math.Inf(1)},
		{"employer_contributions", "unknown"},
		{"gross_pay", -0.004},
		{"benefit_deduction_pre_tax", -0.004},
	} {
		slip := make(map[string]any, len(base))
		for key, value := range base {
			slip[key] = value
		}
		slip[tc.field] = tc.value
		if _, err := payslipAmounts(slip, 2); err == nil {
			t.Errorf("accepted %s=%v", tc.field, tc.value)
		}
	}
}
