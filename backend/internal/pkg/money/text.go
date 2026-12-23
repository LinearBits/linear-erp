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
