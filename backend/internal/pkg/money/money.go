// Package money rounds amounts to a currency's minor units (ISO 4217): cents
// for most currencies, whole units for JPY, thousandths for KWD. An amount
// in minor units is an int64 count of the currency's smallest unit.
package money

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// minorUnits are the ISO 4217 minor units that are not 2 (the frontend's
// CURRENCY_MINOR_UNITS is the same table).
var minorUnits = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"PYG": 0, "RWF": 0, "UGX": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
	"CLF": 4, "UYW": 4,
}

// MaxDecimals is the most minor units any ISO 4217 currency has (CLF,
// UYW): an amount rounded to it is exact in every currency, which is how a
// sum of amounts already in a currency's minor units sheds float noise when
// the currency is not known.
const MaxDecimals = 4

// Decimals is the number of decimals the currency is written and rounded
// with: 2 unless ISO 4217 says otherwise.
func Decimals(currency string) int {
	if d, ok := minorUnits[strings.ToUpper(strings.TrimSpace(currency))]; ok {
		return d
	}
	return 2
}

// Round rounds an amount to the given decimals, half away from zero.
func Round(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	return FromDecimal(decimal.NewFromFloat(v), decimals)
}

// FromDecimal rounds a decimal amount to the currency's minor units via its
// decimal string so a later numeric persist is not taken from InexactFloat64.
func FromDecimal(d decimal.Decimal, decimals int) float64 {
	decimals = currencyDecimals(decimals)
	s := d.Round(int32(decimals)).StringFixed(int32(decimals))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

// ToMinor is the amount in minor units, rounded half away from zero.
func ToMinor(v float64, decimals int) int64 {
	if minor, ok := ToMinorChecked(v, decimals); ok {
		return minor
	}
	if v > 0 {
		return math.MaxInt64
	}
	if v < 0 {
		return math.MinInt64
	}
	return 0
}

// ToMinorChecked converts finite amounts that fit in int64 minor units.
func ToMinorChecked(v float64, decimals int) (int64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	scaled := decimal.NewFromFloat(v).Shift(int32(currencyDecimals(decimals))).Round(0)
	if scaled.GreaterThan(decimal.NewFromInt(math.MaxInt64)) || scaled.LessThan(decimal.NewFromInt(math.MinInt64)) {
		return 0, false
	}
	return scaled.IntPart(), true
}

// CompareRounded compares currency amounts without int64 minor-unit saturation.
// The bool is false for nonfinite input.
func CompareRounded(a, b float64, decimals int) (int, bool) {
	if math.IsNaN(a) || math.IsInf(a, 0) || math.IsNaN(b) || math.IsInf(b, 0) {
		return 0, false
	}
	places := int32(currencyDecimals(decimals))
	return decimal.NewFromFloat(a).Round(places).Cmp(decimal.NewFromFloat(b).Round(places)), true
}

// FromMinor is the amount of a count of minor units.
func FromMinor(m int64, decimals int) float64 {
	return float64(m) / math.Pow10(currencyDecimals(decimals))
}

func currencyDecimals(decimals int) int {
	return min(max(decimals, 0), MaxDecimals)
}

// Allocate splits total (in minor units) across weights with the largest-remainder
// method, so the parts always sum to total exactly. Non-positive weights
// get nothing; with no positive weight the total is spread evenly.
func Allocate(total int64, weights []float64) []int64 {
	out := make([]int64, len(weights))
	if len(weights) == 0 || total == 0 {
		return out
	}
	validWeights := make([]*big.Rat, len(weights))
	sum := new(big.Rat)
	for i, w := range weights {
		if w > 0 && !math.IsInf(w, 0) {
			validWeights[i] = new(big.Rat).SetFloat64(w)
			sum.Add(sum, validWeights[i])
		}
	}
	if sum.Sign() == 0 {
		for i := range validWeights {
			validWeights[i] = big.NewRat(1, 1)
		}
		sum.SetInt64(int64(len(weights)))
	}
	type rem struct {
		idx  int
		frac *big.Rat
	}
	rems := make([]rem, 0, len(weights))
	magnitude := new(big.Int).Abs(big.NewInt(total))
	remaining := new(big.Int).Set(magnitude)
	for i, w := range validWeights {
		if w == nil {
			continue
		}
		exact := new(big.Rat).Mul(new(big.Rat).SetInt(magnitude), w)
		exact.Quo(exact, sum)
		base := new(big.Int).Quo(exact.Num(), exact.Denom())
		remaining.Sub(remaining, base)
		frac := new(big.Rat).Sub(exact, new(big.Rat).SetInt(base))
		if total < 0 {
			base.Neg(base)
		}
		out[i] = base.Int64()
		rems = append(rems, rem{idx: i, frac: frac})
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].frac.Cmp(rems[b].frac) > 0 })
	step := int64(1)
	if total < 0 {
		step = -1
	}
	for k := int64(0); k < remaining.Int64(); k++ {
		out[rems[k].idx] += step
	}
	return out
}
