package service

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// normalizeCompanyHoliday keeps a holiday on its name and calendar day; a
// repeating holiday falls on that month and day every year from its date on.
// The day is not a working day, and it has no payroll status.
func normalizeCompanyHoliday(data map[string]any, create bool) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a holiday has no payroll status")
	}
	for _, field := range []string{"is_working_day", "is_paid"} {
		if _, ok := data[field]; ok {
			return apperr.Validation("a holiday is a day off; it has no working-day flag")
		}
	}
	if create || hasKey(data, "name") {
		name := strings.TrimSpace(conv.AsString(data["name"]))
		if name == "" {
			return apperr.Validation("a holiday needs a name")
		}
		data["name"] = name
	}
	if create || hasKey(data, "holiday_date") {
		if strings.TrimSpace(conv.AsString(data["holiday_date"])) == "" {
			return apperr.Validation("a holiday needs a date")
		}
		day, ok := mapDate(data, "holiday_date")
		if !ok {
			return apperr.Validation("holiday_date must be a YYYY-MM-DD date")
		}
		data["holiday_date"] = day.Format("2006-01-02")
	}
	// The update hook sees the merged record, so both fields are present.
	if mapBool(data, "repeats_yearly") {
		if day, ok := mapDate(data, "holiday_date"); ok && day.Month() == time.February && day.Day() == 29 {
			return apperr.Validation("a holiday on 29 February cannot repeat every year; add it for each leap year instead")
		}
	}
	return nil
}
