package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var timesheetStatuses = []string{"draft", "submitted", "approved", "rejected", "archived"}

// An entry counts toward hourly pay while active; attendance sync voids the
// entries it owns, and a manual entry is removed by deleting it.
var timesheetEntryStatuses = []string{"active", "voided"}

var timesheetRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// The entry's employee is its timesheet's (set in guardEntryCreate), not a
// field the caller sends.
var timesheetEntryRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "work_date", Message: "work_date is required"},
}

// NormalizeTimesheetCreate validates timesheet scaffold entities.
func NormalizeTimesheetCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, timesheetRequiredStrings, false); err != nil {
		return err
	}

	entityplugin.NormalizeNullableString(data, "employee_id")
	entityplugin.NormalizeNullableString(data, "period_start")
	entityplugin.NormalizeNullableString(data, "period_end")
	entityplugin.NormalizeNullableString(data, "submitted_at")

	if err := entityplugin.NormalizeDatePeriod(data, "period_start", "period_end"); err != nil {
		return err
	}

	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: timesheetStatuses, Default: "draft", Message: "invalid timesheet status"}, false); err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(conv.AsString(data["status"]))) != "draft" {
		return apperr.Validation("a timesheet must be created as a draft")
	}
	return nil
}

func NormalizeTimesheetUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, timesheetRequiredStrings, true); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "employee_id")
	entityplugin.NormalizeNullableString(data, "period_start")
	entityplugin.NormalizeNullableString(data, "period_end")
	entityplugin.NormalizeNullableString(data, "submitted_at")
	if err := entityplugin.NormalizeDatePeriod(data, "period_start", "period_end"); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: timesheetStatuses, Default: "", Message: "invalid timesheet status"}, true)
}

// NormalizeTimesheetEntryCreate validates timesheet line entries.
func NormalizeTimesheetEntryCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, timesheetEntryRequiredStrings, false); err != nil {
		return err
	}
	if err := rejectPaidEntryWrite(data); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "clock_in")
	entityplugin.NormalizeNullableString(data, "clock_out")
	entityplugin.NormalizeNullableString(data, "project_id")

	if err := normalizeEntryHours(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: timesheetEntryStatuses, Default: "active", Message: "invalid timesheet entry status"}, false)
}

func NormalizeTimesheetEntryUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, timesheetEntryRequiredStrings, true); err != nil {
		return err
	}
	if err := rejectPaidEntryWrite(data); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "clock_in")
	entityplugin.NormalizeNullableString(data, "clock_out")
	entityplugin.NormalizeNullableString(data, "project_id")

	if err := normalizeEntryHours(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: timesheetEntryStatuses, Default: "", Message: "invalid timesheet entry status"}, true)
}

// maxDayHours bounds one entry and one employee's manual hours on a day.
const maxDayHours = 24.0

// rejectPaidEntryWrite keeps payroll's payment mark off a generic save.
// Attendance and payroll write paid_in_run_id through their own records. An
// edit form sends the stored record back, where an unpaid entry's mark is
// null: that is dropped, not a write.
func rejectPaidEntryWrite(data map[string]any) error {
	if !entityplugin.IsBlank(data["paid_in_run_id"]) {
		return apperr.Validation("payroll marks an entry paid; a save cannot set paid_in_run_id")
	}
	delete(data, "paid_in_run_id")
	return nil
}

// normalizeEntryHours checks the hours present in data (0-24) and its clock
// times (checkEntryClocks).
func normalizeEntryHours(data map[string]any) error {
	if err := rejectPaidEntryWrite(data); err != nil {
		return err
	}
	if hoursVal, ok := data["hours"]; ok && hoursVal != nil {
		hours, okFloat := conv.AsFloat64(hoursVal)
		if !okFloat || math.IsNaN(hours) || hours < 0 || hours > maxDayHours {
			return apperr.Validation("hours must be a number from 0 to 24")
		}
		data["hours"] = money.Round(hours, 2)
	}
	return checkEntryClocks(data)
}

// checkEntryClocks checks, when both clock times are present in data, that
// they are in order, at most a day apart, and that hours match that span
// (hours are set from it when data has none).
func checkEntryClocks(data map[string]any) error {
	zone := entryZone(data["clock_in"], data["clock_out"])
	clockIn, okIn, err := entryInstant(data["clock_in"], zone)
	if err != nil {
		return apperr.Validation("clock_in must be a date-time")
	}
	clockOut, okOut, err := entryInstant(data["clock_out"], zone)
	if err != nil {
		return apperr.Validation("clock_out must be a date-time")
	}
	if okIn && okOut {
		if !clockOut.After(clockIn) {
			return apperr.Validation("clock_out must be after clock_in")
		}
		if clockOut.Sub(clockIn) > 24*time.Hour {
			return apperr.Validation("an entry cannot span more than 24 hours")
		}
		span := math.Round(clockOut.Sub(clockIn).Hours()*100) / 100
		if hoursVal, ok := data["hours"]; ok && hoursVal != nil {
			hours, _ := conv.AsFloat64(hoursVal)
			if math.Abs(hours-span) > 0.01 {
				return apperr.Validation("hours must match the clock times")
			}
		} else {
			data["hours"] = span
		}
	}
	return nil
}

// entryZone is the zone to read a timestamp without an offset in, when it is
// compared with one of values: the database reads such a timestamp in its
// session time zone, which is the offset a stored value comes back with.
func entryZone(values ...any) *time.Location {
	for _, v := range values {
		if raw, ok := v.(string); ok {
			if stored, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw)); err == nil {
				return stored.Location()
			}
		}
	}
	return time.UTC
}

// entryInstant reads an optional timestamp (time.Time or RFC 3339 text; text
// without an offset is read in zone).
func entryInstant(v any, zone *time.Location) (time.Time, bool, error) {
	switch t := v.(type) {
	case nil:
		return time.Time{}, false, nil
	case time.Time:
		return t, !t.IsZero(), nil
	case *time.Time:
		if t == nil {
			return time.Time{}, false, nil
		}
		return *t, !t.IsZero(), nil
	case string:
		raw := strings.TrimSpace(t)
		if raw == "" {
			return time.Time{}, false, nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
			if parsed, err := time.ParseInLocation(layout, raw, zone); err == nil {
				return parsed, true, nil
			}
		}
		return time.Time{}, false, fmt.Errorf("not a timestamp: %q", raw)
	}
	return time.Time{}, false, fmt.Errorf("not a timestamp: %T", v)
}
