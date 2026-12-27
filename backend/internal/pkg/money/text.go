package money

import (
	"strconv"
	"strings"
)

// Text writes v rounded to decimals with commas between the thousands:
// "1,234,567.50".
func Text(v float64, decimals int) string {
	decimals = max(decimals, 0)
	whole, frac, _ := strings.Cut(strconv.FormatFloat(Round(v, decimals), 'f', decimals, 64), ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if frac != "" {
		whole += "." + frac
	}
	return sign + whole
}

// ExactText is Text for an amount whose currency is not at hand: two decimals,
// or up to MaxDecimals when v has them ("1.00", "1.005").
func ExactText(v float64) string {
	decimals := 2
	for decimals < MaxDecimals && Round(v, decimals) != Round(v, MaxDecimals) {
		decimals++
	}
	return Text(v, decimals)
}
