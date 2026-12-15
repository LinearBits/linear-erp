package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

// A price list's dates are whole days in the company's timezone: "valid to
// 6 Oct" (stored as that day's UTC midnight) prices through the 6th there,
// and "valid from 6 Oct" starts at the company's midnight.
func TestPriceListEffective_WholeDaysInTheCompanyTimezone(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	until := types.PriceList{EffectiveTo: &day}
	from := types.PriceList{EffectiveFrom: &day}

	for _, tc := range []struct {
		name string
		list types.PriceList
		now  time.Time
		want bool
	}{
		{"afternoon of the last day", until, time.Date(2026, 10, 6, 15, 0, 0, 0, cairo), true},
		{"last minute of the last day", until, time.Date(2026, 10, 6, 23, 59, 0, 0, cairo), true},
		{"the day after", until, time.Date(2026, 10, 7, 0, 30, 0, 0, cairo), false},
		{"first half hour of the first day", from, time.Date(2026, 10, 6, 0, 30, 0, 0, cairo), true},
		{"the evening before", from, time.Date(2026, 10, 5, 23, 30, 0, 0, cairo), false},
	} {
		if got := priceListEffective(tc.list, tc.now); got != tc.want {
			t.Errorf("%s: effective = %v, want %v", tc.name, got, tc.want)
		}
	}
}
