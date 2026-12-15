package entityplugin

import (
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// NormalizeDatePeriod normalizes two calendar dates and rejects an end before
// the start. A missing side is left unchecked, so an update that may carry one
// side must also run it on the stored row merged with the patch (BeforeUpdate).
func NormalizeDatePeriod(data map[string]any, startField, endField string) error {
	dates := [2]time.Time{}
	for i, field := range []string{startField, endField} {
		raw, present := data[field]
		if !present {
			continue
		}
		if IsBlank(raw) {
			data[field] = nil
			continue
		}
		parsed, err := ParseDateOnly(raw, field)
		if err != nil {
			return apperr.Validation(field + " must be a valid date")
		}
		dates[i] = parsed
		data[field] = parsed.Format(DateOnlyLayout)
	}
	if !dates[0].IsZero() && !dates[1].IsZero() && dates[1].Before(dates[0]) {
		return apperr.Validation(endField + " must be on or after " + startField)
	}
	return nil
}
