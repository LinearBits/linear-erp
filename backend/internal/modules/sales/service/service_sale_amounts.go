package service

import (
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func validateSaleAmounts(subtotal, tax, discount decimal.Decimal) error {
	for _, check := range []struct {
		name string
		val  float64
	}{
		{"subtotal", subtotal.InexactFloat64()},
		{"tax", tax.InexactFloat64()},
		{"discount", discount.InexactFloat64()},
	} {
		if math.IsNaN(check.val) || math.IsInf(check.val, 0) {
			return apperr.Validation(check.name + " must be a finite number")
		}
	}
	if tax.LessThan(decimal.Zero) {
		return apperr.Validation("tax cannot be negative")
	}
	if discount.LessThan(decimal.Zero) {
		return apperr.Validation("discount cannot be negative")
	}
	return nil
}

func resolvedSaleTotal(subtotal, tax, discount, total decimal.Decimal) decimal.Decimal {
	if !saleAmountIsFinite(total) {
		return total
	}
	if total.Equal(decimal.Zero) {
		return subtotal.Add(tax).Sub(discount)
	}
	return total
}

func saleAmountIsFinite(amount decimal.Decimal) bool {
	value := amount.InexactFloat64()
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// saleCurrencyOrDefault normalizes the client's currency label; an empty one
// is resolved to the company base currency by resolveSaleCurrency.
func saleCurrencyOrDefault(currency string) string {
	return strings.ToUpper(strings.TrimSpace(currency))
}

// saleIDNamespace scopes the uuids derived for sales.
var saleIDNamespace = uuid.MustParse("6f1c2a52-3a0d-4f0e-9a51-5e1b7d8c9a10")

// saleID is the sale's primary key, derived from its idempotency key: every
// attempt of one checkout gets the same id, and no client picks a key.
func saleID(tenantID, companyID, idempotencyKey string) string {
	return uuid.NewSHA1(saleIDNamespace, []byte(tenantID+"\x00"+companyID+"\x00"+idempotencyKey)).String()
}
