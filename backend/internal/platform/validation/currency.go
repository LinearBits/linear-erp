package validation

import (
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CompanyCurrency normalizes a company base currency: trimmed, uppercased and
// an ISO 4217 code. Every company must have one, so an empty value fails.
func CompanyCurrency(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "", apperr.Validation("currency is required: every company needs a base currency (ISO 4217 code, e.g. USD)")
	}
	if len(code) != 3 || validate.Var(code, "iso4217") != nil {
		return "", apperr.Validation("currency must be an ISO 4217 currency code (e.g. USD), got " + raw)
	}
	return code, nil
}
