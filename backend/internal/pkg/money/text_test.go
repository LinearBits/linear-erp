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

func TestExactTextKeepsTheThirdDecimal(t *testing.T) {
	for v, want := range map[float64]string{1: "1.00", 1.5: "1.50", 1.005: "1.005", 1234.5678: "1,234.5678", -0.125: "-0.125", 0.1 + 0.2: "0.30"} {
		if got := ExactText(v); got != want {
			t.Errorf("ExactText(%v) = %s, want %s", v, got, want)
		}
	}
}
