package expressions

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"
)

type dateHelperLib struct{}

func (dateHelperLib) CompileOptions() []cel.EnvOption {
	return dateHelperCompileOptions()
}

func (dateHelperLib) ProgramOptions() []cel.ProgramOption {
	return nil
}

func dateHelperCompileOptions() []cel.EnvOption {
	return []cel.EnvOption{
		cel.Function("dateAdd",
			cel.Overload("dateAdd_string_int_string",
				[]*cel.Type{cel.StringType, cel.IntType, cel.StringType},
				cel.StringType,
				cel.FunctionBinding(dateAddFn),
			),
		),
		cel.Function("dateDiff",
			cel.Overload("dateDiff_string_string_string",
				[]*cel.Type{cel.StringType, cel.StringType, cel.StringType},
				cel.IntType,
				cel.FunctionBinding(dateDiffFn),
			),
		),
		cel.Function("formatDate",
			cel.Overload("formatDate_string_string",
				[]*cel.Type{cel.StringType, cel.StringType},
				cel.StringType,
				cel.FunctionBinding(formatDateFn),
			),
			cel.Overload("formatDate_string_string_string",
				[]*cel.Type{cel.StringType, cel.StringType, cel.StringType},
				cel.StringType,
				cel.FunctionBinding(formatDateInZoneFn),
			),
		),
		cel.Function("toDateTime",
			cel.Overload("toDateTime_dyn",
				[]*cel.Type{cel.DynType},
				cel.StringType,
				cel.UnaryBinding(toDateTimeFn),
			),
		),
	}
}

func dateAddFn(values ...ref.Val) ref.Val {
	if len(values) != 3 {
		return types.NewErr("dateAdd expects (iso, amount, unit)")
	}
	iso, ok := values[0].(types.String)
	if !ok {
		return types.NewErr("dateAdd: iso must be string")
	}
	amount, ok := values[1].(types.Int)
	if !ok {
		return types.NewErr("dateAdd: amount must be int")
	}
	unit, ok := values[2].(types.String)
	if !ok {
		return types.NewErr("dateAdd: unit must be string")
	}
	t, err := parseISOTime(string(iso))
	if err != nil {
		return types.NewErr("dateAdd: %v", err)
	}
	shifted, err := shiftTime(t, int64(amount), string(unit))
	if err != nil {
		return types.NewErr("dateAdd: %v", err)
	}
	return types.String(shifted.UTC().Format(time.RFC3339))
}

func dateDiffFn(values ...ref.Val) ref.Val {
	if len(values) != 3 {
		return types.NewErr("dateDiff expects (isoA, isoB, unit)")
	}
	a, ok := values[0].(types.String)
	if !ok {
		return types.NewErr("dateDiff: isoA must be string")
	}
	b, ok := values[1].(types.String)
	if !ok {
		return types.NewErr("dateDiff: isoB must be string")
	}
	unit, ok := values[2].(types.String)
	if !ok {
		return types.NewErr("dateDiff: unit must be string")
	}
	tA, err := parseISOTime(string(a))
	if err != nil {
		return types.NewErr("dateDiff: %v", err)
	}
	tB, err := parseISOTime(string(b))
	if err != nil {
		return types.NewErr("dateDiff: %v", err)
	}
	diff, err := timeDiff(tA, tB, string(unit))
	if err != nil {
		return types.NewErr("dateDiff: %v", err)
	}
	return types.Int(diff)
}

func formatDateFn(values ...ref.Val) ref.Val {
	if len(values) != 2 {
		return types.NewErr("formatDate expects (iso, layout)")
	}
	iso, ok := values[0].(types.String)
	if !ok {
		return types.NewErr("formatDate: iso must be string")
	}
	layout, ok := values[1].(types.String)
	if !ok {
		return types.NewErr("formatDate: layout must be string")
	}
	t, err := parseISOTime(string(iso))
	if err != nil {
		return types.NewErr("formatDate: %v", err)
	}
	return types.String(t.Format(string(layout)))
}

// formatDateInZoneFn is formatDate(iso, layout, zone): the time as the clock
// of an IANA zone shows it, so a date written for a person in Cairo is
// Cairo's calendar day and not UTC's.
func formatDateInZoneFn(values ...ref.Val) ref.Val {
	if len(values) != 3 {
		return types.NewErr("formatDate expects (iso, layout, zone)")
	}
	zone, ok := values[2].(types.String)
	if !ok {
		return types.NewErr("formatDate: zone must be string")
	}
	loc, err := time.LoadLocation(strings.TrimSpace(string(zone)))
	if err != nil || strings.EqualFold(strings.TrimSpace(string(zone)), "local") {
		return types.NewErr("formatDate: unknown timezone %q", string(zone))
	}
	iso, ok := values[0].(types.String)
	if !ok {
		return types.NewErr("formatDate: iso must be string")
	}
	layout, ok := values[1].(types.String)
	if !ok {
		return types.NewErr("formatDate: layout must be string")
	}
	t, err := parseISOTime(string(iso))
	if err != nil {
		return types.NewErr("formatDate: %v", err)
	}
	return types.String(t.In(loc).Format(string(layout)))
}

func toDateTimeFn(val ref.Val) ref.Val {
	switch x := val.(type) {
	case types.String:
		t, err := parseISOTime(string(x))
		if err != nil {
			return types.NewErr("toDateTime: %v", err)
		}
		return types.String(t.UTC().Format(time.RFC3339))
	case types.Int:
		return types.String(time.Unix(int64(x), 0).UTC().Format(time.RFC3339))
	case types.Double:
		return types.String(time.Unix(int64(x), 0).UTC().Format(time.RFC3339))
	default:
		return types.NewErr("toDateTime: unsupported type")
	}
}

func parseISOTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	if sec, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(sec, 0).UTC(), nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid timestamp %q", raw)
}

func shiftTime(t time.Time, amount int64, unit string) (time.Time, error) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "day", "days", "d":
		return t.AddDate(0, 0, int(amount)), nil
	case "hour", "hours", "h":
		return addDuration(t, amount, time.Hour)
	case "minute", "minutes", "m":
		return addDuration(t, amount, time.Minute)
	case "second", "seconds", "s":
		return addDuration(t, amount, time.Second)
	default:
		return time.Time{}, fmt.Errorf("unsupported unit %q", unit)
	}
}

// addDuration adds amount units to t, rejecting amounts whose product would
// wrap time.Duration and land on a date in the wrong direction.
func addDuration(t time.Time, amount int64, unit time.Duration) (time.Time, error) {
	limit := int64(math.MaxInt64) / int64(unit)
	if amount > limit || amount < -limit {
		return time.Time{}, fmt.Errorf("amount %d is out of range", amount)
	}
	return t.Add(time.Duration(amount) * unit), nil
}

func timeDiff(a, b time.Time, unit string) (int64, error) {
	// Whole seconds from Unix() rather than a.Sub(b): Sub saturates at about
	// 292 years, so wider gaps came back clamped.
	seconds := a.Unix() - b.Unix()
	nanos := a.Nanosecond() - b.Nanosecond()
	if seconds > 0 && nanos < 0 {
		seconds--
	} else if seconds < 0 && nanos > 0 {
		seconds++
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "day", "days", "d":
		return seconds / 86400, nil
	case "hour", "hours", "h":
		return seconds / 3600, nil
	case "minute", "minutes", "m":
		return seconds / 60, nil
	case "second", "seconds", "s":
		return seconds, nil
	default:
		return 0, fmt.Errorf("unsupported unit %q", unit)
	}
}
