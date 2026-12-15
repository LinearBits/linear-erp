package templateengine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/aymerick/raymond"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func registerCurrencyHelpers() {
	registerHelper("formatCurrency", formatCurrency)
	registerHelper("receiptMoney", receiptMoney)
}

// formatCurrency writes a stored amount with the currency's minor units and
// its code, e.g. "1,234.500 KWD".
func formatCurrency(amount any, currency string, _ *raymond.Options) string {
	if amount == nil {
		return ""
	}
	val, ok := conv.AsFloat64(amount)
	if !ok {
		return fmt.Sprintf("%v %s", amount, currency)
	}
	return strings.TrimSpace(formatNumber(val, money.Decimals(currency)) + " " + strings.ToUpper(strings.TrimSpace(currency)))
}

// formatNumber formats a float64 with the given decimal places and thousands separators.
func formatNumber(val float64, decimals int) string {
	decimals = max(decimals, 0)
	str := strconv.FormatFloat(money.Round(val, decimals), 'f', decimals, 64)
	parts := strings.Split(str, ".")
	integer := parts[0]
	negative := strings.HasPrefix(integer, "-")
	if negative {
		integer = integer[1:]
	}

	var result strings.Builder
	if negative {
		result.WriteByte('-')
	}
	for i, c := range integer {
		if i > 0 && (len(integer)-i)%3 == 0 {
			result.WriteByte(',')
		}
		result.WriteRune(c)
	}
	if len(parts) > 1 {
		result.WriteByte('.')
		result.WriteString(parts[1])
	}
	return result.String()
}
