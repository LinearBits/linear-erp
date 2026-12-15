package plugincaps

import (
	"context"
	"time"
)

// BaseCurrencyRateRequest asks for the rate converting a document currency
// into the company base currency on a date.
type BaseCurrencyRateRequest struct {
	TenantID  string
	CompanyID string
	// Currency is the document currency; empty means the base currency.
	Currency string
	// Date is the document date; zero means today.
	Date time.Time
	// Label names the document in the error returned when no rate is in force.
	Label string
}

// BaseCurrencyRate is how one unit of a document currency converts into the
// company base currency. Rate is 1 unless Foreign.
type BaseCurrencyRate struct {
	Rate    float64
	Base    string
	Foreign bool
}

// BaseCurrencyRater resolves the dated exchange rate (the latest rate on or
// before the date) a foreign-currency document is valued at in the ledger. A
// foreign currency with no rate in force is a validation error.
type BaseCurrencyRater interface {
	BaseCurrencyRate(ctx context.Context, req BaseCurrencyRateRequest) (BaseCurrencyRate, error)
}
