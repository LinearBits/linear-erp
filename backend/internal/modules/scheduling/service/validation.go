package service

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// maxShiftLength bounds one shift; anything longer is an entry mistake.
const maxShiftLength = 24 * time.Hour

var scheduleRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "schedule name is required"},
}

var shiftRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "schedule_id", Message: "schedule_id is required"},
	{Field: "employee_id", Message: "employee_id is required"},
}

// normalizeScheduleFields trims and canonicalizes the schedule fields present
// in data; on create the name and both dates are required.
func normalizeScheduleFields(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, scheduleRequiredStrings, isUpdate); err != nil {
		return err
	}
	for _, field := range []string{"start_date", "end_date"} {
		raw, present := data[field]
		if !present && isUpdate {
			continue
		}
		d, err := entityplugin.ParseDateOnly(raw, field)
		if err != nil {
			return err
		}
		data[field] = d.Format(entityplugin.DateOnlyLayout)
	}
	if raw, present := data["timezone"]; present {
		name := strings.TrimSpace(conv.AsString(raw))
		if name == "" {
			if isUpdate {
				return apperr.Validation("timezone is required")
			}
			delete(data, "timezone")
			return nil
		}
		if _, err := time.LoadLocation(name); err != nil {
			return apperr.Validation("timezone must be an IANA name such as Africa/Cairo")
		}
		data["timezone"] = name
	}
	return nil
}

// normalizeShiftFields trims ids and canonicalizes shift times to UTC RFC3339.
func normalizeShiftFields(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, shiftRequiredStrings, isUpdate); err != nil {
		return err
	}
	for _, field := range []string{"shift_start", "shift_end"} {
		raw, present := data[field]
		if !present && isUpdate {
			continue
		}
		t, err := parseInstant(raw)
		if err != nil {
			return apperr.Validation(field + " must be a date-time with a timezone offset (RFC 3339)")
		}
		data[field] = t.UTC().Format(time.RFC3339)
	}
	return nil
}

// schedulePeriod is the schedule's date range in its own timezone.
type schedulePeriod struct {
	start, end time.Time // midnight of start_date and of the day after end_date
	loc        *time.Location
}

func periodOf(schedule map[string]any) (schedulePeriod, error) {
	start, err := entityplugin.ParseDateOnly(schedule["start_date"], "start_date")
	if err != nil {
		return schedulePeriod{}, err
	}
	end, err := entityplugin.ParseDateOnly(schedule["end_date"], "end_date")
	if err != nil {
		return schedulePeriod{}, err
	}
	if end.Before(start) {
		return schedulePeriod{}, apperr.Validation("end_date must be on or after start_date")
	}
	name := strings.TrimSpace(conv.AsString(schedule["timezone"]))
	if name == "" {
		name = "UTC"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return schedulePeriod{}, apperr.Validation("timezone must be an IANA name such as Africa/Cairo")
	}
	return schedulePeriod{
		start: time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc),
		end:   time.Date(end.Year(), end.Month(), end.Day()+1, 0, 0, 0, 0, loc),
		loc:   loc,
	}, nil
}

// contains reports whether a shift starting at t starts on one of the
// schedule's days (an overnight shift may end after the last day).
func (p schedulePeriod) contains(t time.Time) bool {
	return !t.Before(p.start) && t.Before(p.end)
}

// shiftWindow returns a shift's start and end, checking their order and length.
func shiftWindow(shift map[string]any) (time.Time, time.Time, error) {
	start, err := parseInstant(shift["shift_start"])
	if err != nil {
		return time.Time{}, time.Time{}, apperr.Validation("shift_start must be a date-time with a timezone offset (RFC 3339)")
	}
	end, err := parseInstant(shift["shift_end"])
	if err != nil {
		return time.Time{}, time.Time{}, apperr.Validation("shift_end must be a date-time with a timezone offset (RFC 3339)")
	}
	if !end.After(start) {
		return start, end, apperr.Validation("shift_end must be after shift_start")
	}
	if end.Sub(start) > maxShiftLength {
		return start, end, apperr.Validation("a shift cannot be longer than 24 hours")
	}
	return start, end, nil
}

// checkShiftInSchedule validates a shift's times against its schedule.
func checkShiftInSchedule(shift, schedule map[string]any) error {
	start, _, err := shiftWindow(shift)
	if err != nil {
		return err
	}
	period, err := periodOf(schedule)
	if err != nil {
		return err
	}
	if !period.contains(start) {
		return apperr.Validation("the shift must start between the schedule's start_date and end_date (" +
			conv.AsString(schedule["timezone"]) + ")")
	}
	return nil
}

func parseInstant(v any) (time.Time, error) {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, apperr.Validation("empty time")
		}
		return t, nil
	case string:
		return time.Parse(time.RFC3339, strings.TrimSpace(t))
	default:
		return time.Time{}, apperr.Validation("not a time")
	}
}
