package money

import (
	"math"
	"math/big"
	"testing"
)

func TestMoneyRoundingPreservesValuesBelowHalf(t *testing.T) {
	if got := Round(1.0049999996, 2); got != 1 {
		t.Fatalf("Round = %v", got)
	}
	if got := ToMinor(1.0049999996, 2); got != 100 {
		t.Fatalf("ToMinor = %v", got)
	}
	if got := Round(1e18, 2); got != 1e18 {
		t.Fatalf("large amount changed sign or magnitude: %v", got)
	}
}

func TestToMinorBoundsAndCurrencyPrecision(t *testing.T) {
	for _, tc := range []struct {
		amount   float64
		decimals int
		want     int64
	}{
		{1e18, 2, math.MaxInt64}, {-1e18, 2, math.MinInt64},
		{math.NaN(), 2, 0}, {1.25, -1, 1}, {1, math.MaxInt, 10000},
	} {
		if got := ToMinor(tc.amount, tc.decimals); got != tc.want {
			t.Errorf("ToMinor(%v, %d) = %d, want %d", tc.amount, tc.decimals, got, tc.want)
		}
	}
}

func TestToMinorCheckedRejectsOutOfRangeAmounts(t *testing.T) {
	for _, amount := range []float64{1e18, -1e18, math.NaN(), math.Inf(1)} {
		if _, ok := ToMinorChecked(amount, 2); ok {
			t.Errorf("accepted out-of-range amount %v", amount)
		}
	}
	if minor, ok := ToMinorChecked(1.25, 2); !ok || minor != 125 {
		t.Fatalf("valid amount = %d, ok=%v", minor, ok)
	}
}

func TestAllocateConservesExtremeTotalsAndWeights(t *testing.T) {
	for _, total := range []int64{1, -1, 101, -101, math.MaxInt64, math.MinInt64} {
		for _, weights := range [][]float64{{1, 1, 1}, {math.MaxFloat64, math.MaxFloat64, 1}, {math.NaN(), math.Inf(1), 2}, {0, -1, math.NaN()}} {
			parts := Allocate(total, weights)
			sum := new(big.Int)
			for _, part := range parts {
				if total > 0 && part < 0 || total < 0 && part > 0 {
					t.Fatalf("allocation sign reversed: %v", parts)
				}
				sum.Add(sum, big.NewInt(part))
			}
			if sum.Cmp(big.NewInt(total)) != 0 {
				t.Fatalf("allocation %v sums to %v, want %d", parts, sum, total)
			}
		}
	}
}
