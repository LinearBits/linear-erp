package service

import (
	"fmt"
	"testing"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
)

func TestMonthsAfterKeepsTheDayOrTheMonthsEnd(t *testing.T) {
	for _, tc := range []struct {
		from   time.Time
		months int
		want   string
	}{
		{day(2026, 1, 31), 1, "2026-02-28"},
		{day(2026, 1, 31), 2, "2026-03-31"},
		{day(2027, 12, 30), 2, "2028-02-29"},
		{day(2026, 6, 15), 0, "2026-06-15"},
		{day(2026, 6, 15), 18, "2027-12-15"},
	} {
		if got := monthsAfter(tc.from, tc.months).Format(time.DateOnly); got != tc.want {
			t.Errorf("%d months after %s = %s, want %s", tc.months, tc.from.Format(time.DateOnly), got, tc.want)
		}
	}
}

func TestPlanInstallmentsAddsUpToTheLoan(t *testing.T) {
	for _, tc := range []struct {
		amount, each float64
		decimals     int
		want         []string
	}{
		{1000, 300, 2, []string{"2026-01-31 300", "2026-02-28 300", "2026-03-31 300", "2026-04-30 100"}},
		{100, 33.33, 2, []string{"2026-01-31 33.33", "2026-02-28 33.33", "2026-03-31 33.33", "2026-04-30 0.01"}},
		{10.5, 5.255, 3, []string{"2026-01-31 5.255", "2026-02-28 5.245"}},
		{100, 100, 0, []string{"2026-01-31 100"}},
		{0, 100, 2, nil},
	} {
		var got []string
		for _, inst := range planInstallments(tc.amount, tc.each, day(2026, 1, 31), tc.decimals) {
			got = append(got, fmt.Sprintf("%s %v", inst.due.Format(time.DateOnly), inst.amount))
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%v by %v = %v, want %v", tc.amount, tc.each, got, tc.want)
		}
	}
}

func TestNormalizeLoan(t *testing.T) {
	loan := func(extra map[string]any) map[string]any {
		out := map[string]any{"principal": 1200.0, "installment_amount": 100.0, "first_deduction_date": "2026-07-31"}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	advance := loan(map[string]any{"installment_amount": nil})
	if err := normalizeLoan(advance, 2); err != nil || advance["kind"] != types.LoanKindAdvance || advance["installment_amount"] != 1200.0 {
		t.Fatalf("an advance with no instalment comes off one pay: %v, %v", advance, err)
	}
	for name, bad := range map[string]map[string]any{
		"kind": {"kind": "gift"}, "no amount": {"principal": 0}, "too many decimals": {"principal": 10.001},
		"non-numeric instalment":   {"installment_amount": "lots"},
		"instalment over the loan": {"installment_amount": 1201.0}, "over ten years": {"installment_amount": 9.0}, "date": {"first_deduction_date": "soon"},
	} {
		if err := normalizeLoan(loan(bad), 2); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
