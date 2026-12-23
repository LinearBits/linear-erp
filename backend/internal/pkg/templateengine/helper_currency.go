package templateengine

import (
	"fmt"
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
	return strings.TrimSpace(money.Text(val, money.Decimals(currency)) + " " + strings.ToUpper(strings.TrimSpace(currency)))
}
