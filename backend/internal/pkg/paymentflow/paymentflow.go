// Package paymentflow reads a payment row as cash coming in or going out. A
// payment's direction is "in" or "out" and its amount is never negative (both
// are database constraints), so the sign of cash moved is its direction.
package paymentflow

// The payment directions.
const (
	In  = "in"
	Out = "out"
)

// IsOutflow reports whether a payment moves cash out of the company.
func IsOutflow(direction string) bool { return direction == Out }

// Amount is the cash moved by a payment, in base currency when the row
// carries an exchange rate.
func Amount(amount, exchangeRate float64) float64 {
	if exchangeRate <= 0 {
		exchangeRate = 1
	}
	return amount * exchangeRate
}

func column(alias, c string) string {
	if alias == "" {
		return c
	}
	return alias + "." + c
}

// SQLIsOutflow is the SQL form of IsOutflow over a payments row (alias may be
// empty or a table alias such as "p").
func SQLIsOutflow(alias string) string {
	return "(" + column(alias, "direction") + " = '" + Out + "')"
}

// SQLAmount is the SQL form of Amount over a payments row: what it settles
// less the tax deducted from it, which did not move as cash.
func SQLAmount(alias string) string {
	rate := column(alias, "exchange_rate")
	return "((COALESCE(" + column(alias, "amount") + ", 0) - COALESCE(" + column(alias, "withholding_amount") + ", 0)) * CASE WHEN " + rate + " > 0 THEN " + rate + " ELSE 1 END)"
}
