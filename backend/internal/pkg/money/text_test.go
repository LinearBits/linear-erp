package money

import "testing"

func TestText(t *testing.T) {
	for _, tc := range []struct {
		v        float64
		decimals int
		want     string
	}{
		{0, 2, "0.00"}, {999.995, 2, "1,000.00"}, {1250, 2, "1,250.00"}, {-1234567.5, 2, "-1,234,567.50"},
		{100000, 0, "100,000"}, {5, 3, "5.000"}, {-999, 0, "-999"}, {12, -1, "12"},
	} {
		if got := Text(tc.v, tc.decimals); got != tc.want {
			t.Errorf("Text(%v, %d) = %q, want %q", tc.v, tc.decimals, got, tc.want)
		}
	}
}
