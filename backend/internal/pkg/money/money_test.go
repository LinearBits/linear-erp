package money

import (
	"math"
	"testing"

	"github.com/shopspring/decimal"
)

func TestCompareRoundedBeyondMinorInt64(t *testing.T) {
	if got, valid := CompareRounded(100_000_010_000_000_000, 100_000_000_000_000_000, 2); !valid || got <= 0 {
		t.Fatalf("large rounded comparison = %d, valid %t", got, valid)
	}
	if got, valid := CompareRounded(1.004, 1, 2); !valid || got != 0 {
		t.Fatalf("currency-rounded comparison = %d, valid %t", got, valid)
	}
	if _, valid := CompareRounded(math.NaN(), 1, 2); valid {
		t.Fatal("nonfinite amount compared as valid")
	}
}

func TestDecimals(t *testing.T) {
	t.Parallel()
	for currency, want := range map[string]int{"USD": 2, "eur": 2, "": 2, "JPY": 0, " kwd ": 3, "BHD": 3, "OMR": 3, "JOD": 3} {
		if got := Decimals(currency); got != want {
			t.Errorf("Decimals(%q) = %d, want %d", currency, got, want)
		}
	}
}

func TestRound(t *testing.T) {
	t.Parallel()
	cases := []struct {
		v        float64
		decimals int
		want     float64
	}{
		{1.005, 2, 1.01},
		{-1.005, 2, -1.01},
		{2.675, 2, 2.68},
		{1.0005, 3, 1.001},
		{1.2344, 3, 1.234},
		{149.5, 0, 150},
		{149.4, 0, 149},
	}
	for _, c := range cases {
		if got := Round(c.v, c.decimals); got != c.want {
			t.Errorf("Round(%v, %d) = %v, want %v", c.v, c.decimals, got, c.want)
		}
	}
}

func TestMinorUnits(t *testing.T) {
	t.Parallel()
	if got := ToMinor(12.345, 3); got != 12345 {
		t.Fatalf("ToMinor(12.345, 3) = %d", got)
	}
	if got := ToMinor(1500, 0); got != 1500 {
		t.Fatalf("ToMinor(1500, 0) = %d", got)
	}
	if got := FromMinor(12345, 3); got != 12.345 {
		t.Fatalf("FromMinor(12345, 3) = %v", got)
	}
}

func TestFromDecimal(t *testing.T) {
	t.Parallel()
	d := decimal.RequireFromString("1.005")
	if got := FromDecimal(d, 2); got != 1.01 {
		t.Fatalf("FromDecimal(1.005, 2) = %v, want 1.01", got)
	}
}
