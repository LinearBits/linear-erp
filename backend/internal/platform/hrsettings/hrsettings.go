// Package hrsettings is the company's HR & payroll settings (Settings > HR &
// payroll): system_settings rows of the "hr" and "payroll" categories. Every
// key here has a reader; Validate refuses any other key and any value out of
// range. Readers use Load, which falls back to the default for a missing or
// unreadable value, so a bad row never breaks leave, attendance or payroll.
//
// The weekend and the pay period are company columns (companies.settings),
// read by HR's work calendar; they are not in this package.
package hrsettings

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Categories of the rows.
const (
	CategoryHR      = "hr"
	CategoryPayroll = "payroll"
)

// HR keys.
const (
	KeyEmployeeNumberAuto   = "employee_number_auto"
	KeyEmployeeNumberPrefix = "employee_number_prefix"
	KeyEmployeeNumberDigits = "employee_number_digits"
	KeyLeaveManagerHours    = "leave_manager_hours"
	KeyWorkdayStart         = "workday_start"
	KeyLateGraceMinutes     = "late_grace_minutes"
)

// Payroll keys.
const (
	KeyPayDay              = "pay_day"
	KeyUnpaidLeaveDayBasis = "unpaid_leave_day_basis"
	KeyOvertimeEnabled     = "overtime_enabled"
	KeyOvertimeAfterHours  = "overtime_after_hours"
	KeyOvertimeMultiplier  = "overtime_multiplier"
	KeyEnforcePayPeriod    = "enforce_pay_period"
	KeyStandardDailyHours  = "standard_daily_hours"
	KeyHourlyHolidayPay    = "hourly_holiday_pay"
	KeyStaffLoanRequests   = "staff_loan_requests"
)

// Unpaid-leave day bases: a day of unpaid leave costs the period's salary
// over its working days, or a month's salary over 30.
const (
	DayBasisWorkingDays = "working_days"
	DayBasisCalendar30  = "calendar_30"
)

// Holiday pay of hourly staff: none, the hours of a working day less those
// they worked, or a full working day on top of the hours they worked.
const (
	HolidayPayOff           = "off"
	HolidayPayWhenNotWorked = "when_not_worked"
	HolidayPayAlways        = "always"
)

// Limits on the values.
const (
	MaxPrefixLength      = 10
	MinNumberDigits      = 1
	MaxNumberDigits      = 10
	MinLeaveManagerHours = 1
	MaxLeaveManagerHours = 720
	MaxLateGraceMinutes  = 240
	MaxPayDay            = 31
	MinOvertimeAfter     = 1
	MaxOvertimeAfter     = 24
	MinOvertimeRate      = 1
	MaxOvertimeRate      = 5
	MinStandardHours     = 1
	MaxStandardHours     = 24
)

// Settings are one company's HR & payroll settings.
type Settings struct {
	// EmployeeNumberAuto numbers a new employee saved without a number:
	// prefix plus the next number of the company's series, zero-padded to
	// EmployeeNumberDigits. A number typed by hand is kept.
	EmployeeNumberAuto   bool
	EmployeeNumberPrefix string
	EmployeeNumberDigits int
	// LeaveManagerHours is how long a manager has to decide a report's leave
	// before the company administrators may decide it too.
	LeaveManagerHours int
	// WorkdayStart ("HH:MM", company time) and LateGraceMinutes: a clock-in
	// later than start plus grace is recorded as late. Empty is off.
	WorkdayStart     string
	LateGraceMinutes int

	// PayDay is the default pay date of a run: 0 is the last day of the
	// period, 1–31 that day of the month the period ends in (the month's
	// last day when shorter).
	PayDay              int
	UnpaidLeaveDayBasis string
	// Overtime: approved hours over OvertimeAfterHours in a day are paid at
	// OvertimeMultiplier times the rate; hourly staff's always, salaried
	// staff's from OvertimeSalariedFrom (see TimePay).
	OvertimeEnabled    bool
	OvertimeAfterHours float64
	OvertimeMultiplier float64
	// EnforcePayPeriod refuses a payroll run whose dates are not exactly
	// one of the company's pay periods.
	EnforcePayPeriod bool
	// StandardDailyHours is what a day off pays hourly staff (approved paid
	// leave, and holidays by HourlyHolidayPay), less the hours their
	// timesheets have for the day.
	StandardDailyHours float64
	HourlyHolidayPay   string
	// StaffLoanRequests lets staff ask for a salary advance or loan themselves.
	StaffLoanRequests bool

	Leaving
	TimePay
	CommissionPay
}

// Defaults are the settings of a company that never saved any; they are how
// HR and payroll behaved before the settings existed.
func Defaults() Settings {
	return Settings{
		EmployeeNumberPrefix: "EMP-",
		EmployeeNumberDigits: 4,
		LeaveManagerHours:    48,
		UnpaidLeaveDayBasis:  DayBasisWorkingDays,
		OvertimeAfterHours:   8,
		OvertimeMultiplier:   1.5,
		StandardDailyHours:   8,
		HourlyHolidayPay:     HolidayPayOff,
		Leaving:              leavingDefaults(),
		CommissionPay:        commissionPayDefaults(),
	}
}

// Lister reads system_settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's settings. A missing company reads the defaults.
// Each value that is missing or fails Validate keeps its default.
func Load(ctx context.Context, crud Lister, companyID string) (Settings, error) {
	out := Defaults()
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || crud == nil {
		return out, nil
	}
	for _, category := range []string{CategoryHR, CategoryPayroll} {
		rows, err := listRows(ctx, crud, companyID, category)
		if err != nil {
			return Defaults(), err
		}
		for _, row := range rows {
			out.apply(category, strings.TrimSpace(conv.AsString(row["setting_key"])), DecodeValue(row["setting_value"]))
		}
	}
	return out, nil
}

func listRows(ctx context.Context, crud Lister, companyID, category string) ([]map[string]any, error) {
	filters := map[string]any{"category": category, "company_id": companyID, "__skip_total": true}
	const pageSize int32 = 100
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := crud.List(ctx, "SystemSetting", filters, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if strings.TrimSpace(conv.AsString(row["company_id"])) == companyID || row["company_id"] == nil {
				out = append(out, row)
			}
		}
		if len(rows) < int(pageSize) {
			return out, nil
		}
	}
}

func (s *Settings) apply(category, key string, value any) {
	value = prefixAsText(key, value)
	if CategoryOf(key) != category || Validate(key, value) != nil {
		return
	}
	switch key {
	case KeyEmployeeNumberAuto:
		s.EmployeeNumberAuto = value.(bool)
	case KeyEmployeeNumberPrefix:
		s.EmployeeNumberPrefix = strings.TrimSpace(value.(string))
	case KeyEmployeeNumberDigits:
		s.EmployeeNumberDigits, _ = intValue(value)
	case KeyLeaveManagerHours:
		s.LeaveManagerHours, _ = intValue(value)
	case KeyWorkdayStart:
		s.WorkdayStart = strings.TrimSpace(value.(string))
	case KeyLateGraceMinutes:
		s.LateGraceMinutes, _ = intValue(value)
	case KeyPayDay:
		s.PayDay, _ = intValue(value)
	case KeyUnpaidLeaveDayBasis:
		s.UnpaidLeaveDayBasis = strings.TrimSpace(value.(string))
	case KeyOvertimeEnabled:
		s.OvertimeEnabled = value.(bool)
	case KeyOvertimeAfterHours:
		s.OvertimeAfterHours, _ = floatValue(value)
	case KeyOvertimeMultiplier:
		s.OvertimeMultiplier, _ = floatValue(value)
	case KeyEnforcePayPeriod:
		s.EnforcePayPeriod = value.(bool)
	case KeyStandardDailyHours:
		s.StandardDailyHours, _ = floatValue(value)
	case KeyHourlyHolidayPay:
		s.HourlyHolidayPay = value.(string)
	case KeyStaffLoanRequests:
		s.StaffLoanRequests = value.(bool)
	default:
		s.Leaving.apply(key, value)
		s.TimePay.apply(key, value)
		s.CommissionPay.apply(key, value)
	}
}

// CategoryOf is the category a key is stored in; "" for an unknown key.
func CategoryOf(key string) string {
	switch key {
	case KeyEmployeeNumberAuto, KeyEmployeeNumberPrefix, KeyEmployeeNumberDigits,
		KeyLeaveManagerHours, KeyWorkdayStart, KeyLateGraceMinutes:
		return CategoryHR
	case KeyPayDay, KeyUnpaidLeaveDayBasis, KeyOvertimeEnabled, KeyOvertimeAfterHours, KeyOvertimeMultiplier,
		KeyEnforcePayPeriod, KeyStandardDailyHours, KeyHourlyHolidayPay, KeyStaffLoanRequests:
		return CategoryPayroll
	}
	if isLeavingKey(key) || isTimePayKey(key) || isCommissionPayKey(key) {
		return CategoryPayroll
	}
	return ""
}

var prefixRe = regexp.MustCompile(`^[A-Za-z0-9/_-]*$`)

// Validate checks one setting's decoded value (DecodeValue). A key this
// package does not know is refused: a setting nothing reads is a bug.
func Validate(key string, value any) error {
	text, isText := value.(string)
	_, isBool := value.(bool)
	switch key {
	case KeyEmployeeNumberAuto, KeyOvertimeEnabled, KeyEnforcePayPeriod, KeyStaffLoanRequests:
		if !isBool {
			return apperr.Validation(key + " must be true or false")
		}
	case KeyEmployeeNumberPrefix:
		t := strings.TrimSpace(text)
		if !isText || len(t) > MaxPrefixLength || !prefixRe.MatchString(t) {
			return apperr.Validation(fmt.Sprintf("the employee number prefix is up to %d letters, digits, -, _ or /", MaxPrefixLength))
		}
	case KeyEmployeeNumberDigits:
		return intInRange("employee number digits", value, MinNumberDigits, MaxNumberDigits)
	case KeyLeaveManagerHours:
		return intInRange("the manager's time to decide leave (hours)", value, MinLeaveManagerHours, MaxLeaveManagerHours)
	case KeyWorkdayStart:
		if !isText {
			return apperr.Validation("the start of the working day is a time like 09:00")
		}
		if _, _, ok := ParseClock(text); !ok && strings.TrimSpace(text) != "" {
			return apperr.Validation("the start of the working day is a time like 09:00")
		}
	case KeyLateGraceMinutes:
		return intInRange("late grace minutes", value, 0, MaxLateGraceMinutes)
	case KeyPayDay:
		return intInRange("the pay day", value, 0, MaxPayDay)
	case KeyUnpaidLeaveDayBasis:
		if !isText || (text != DayBasisWorkingDays && text != DayBasisCalendar30) {
			return apperr.Validation("the unpaid leave day basis must be working_days or calendar_30")
		}
	case KeyOvertimeAfterHours:
		return floatInRange("overtime starts after (hours a day)", value, MinOvertimeAfter, MaxOvertimeAfter)
	case KeyOvertimeMultiplier:
		return floatInRange("the overtime rate", value, MinOvertimeRate, MaxOvertimeRate)
	case KeyStandardDailyHours:
		return floatInRange("the hours in a working day", value, MinStandardHours, MaxStandardHours)
	case KeyHourlyHolidayPay:
		if !isText || (text != HolidayPayOff && text != HolidayPayWhenNotWorked && text != HolidayPayAlways) {
			return apperr.Validation("holiday pay for hourly staff must be off, when_not_worked or always")
		}
	default:
		if isLeavingKey(key) {
			return validateLeaving(key, value)
		}
		if isTimePayKey(key) {
			return validateTimePay(key, value)
		}
		if isCommissionPayKey(key) {
			return validateCommissionPay(key, value)
		}
		return apperr.Validation(fmt.Sprintf("%q is not an HR or payroll setting", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass; hr and payroll rows must hold a known key of that category and a
// valid value.
func ValidateRow(category, key string, raw any) error {
	category = strings.TrimSpace(strings.ToLower(category))
	if category != CategoryHR && category != CategoryPayroll {
		return nil
	}
	key = strings.TrimSpace(key)
	if CategoryOf(key) != category {
		return apperr.Validation(fmt.Sprintf("%q is not a %s setting", key, category))
	}
	return Validate(key, prefixAsText(key, DecodeValue(raw)))
}

// prefixAsText keeps a digits-only employee number prefix or payslip line ("12",
// which DecodeValue reads as a number) as the text it was saved as.
func prefixAsText(key string, value any) any {
	if n, ok := value.(float64); ok && (key == KeyEmployeeNumberPrefix || key == KeyCommissionPayName) {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return value
}

// ParseClock reads "HH:MM" (24-hour).
func ParseClock(text string) (hour, minute int, ok bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(text))
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// LateAfter is the latest on-time clock-in on day (a date) in loc: the
// working day's start plus the grace minutes. ok is false when lateness is
// off (no start set).
func (s Settings) LateAfter(day time.Time, loc *time.Location) (time.Time, bool) {
	h, m, ok := ParseClock(s.WorkdayStart)
	if !ok {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc)
	return start.Add(time.Duration(s.LateGraceMinutes) * time.Minute), true
}

// EmployeeNumber formats the n-th employee number.
func (s Settings) EmployeeNumber(n int64) string {
	return fmt.Sprintf("%s%0*d", s.EmployeeNumberPrefix, s.EmployeeNumberDigits, n)
}

// PayDate is the default pay date of a period ending on end (a date).
func (s Settings) PayDate(end time.Time) time.Time {
	if s.PayDay <= 0 {
		return end
	}
	last := time.Date(end.Year(), end.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(end.Year(), end.Month(), min(s.PayDay, last), 0, 0, 0, 0, time.UTC)
}

// Store reads and writes system_settings rows (plugincaps.CRUDPort satisfies it).
type Store interface {
	Lister
	Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
}

// Save validates and writes values (key → value) for the company: a key's
// row is updated when it has one, else created. Nothing is written when any
// value is invalid.
func Save(ctx context.Context, store Store, tenantID, companyID string, values map[string]any) error {
	companyID = strings.TrimSpace(companyID)
	if companyID == "" {
		return apperr.Validation("company_id is required")
	}
	for key, value := range values {
		if err := Validate(key, value); err != nil {
			return err
		}
	}
	existing := map[string]string{}
	for _, category := range []string{CategoryHR, CategoryPayroll} {
		rows, err := listRows(ctx, store, companyID, category)
		if err != nil {
			return err
		}
		for _, row := range rows {
			existing[category+"/"+strings.TrimSpace(conv.AsString(row["setting_key"]))] = conv.AsString(row["id"])
		}
	}
	for key, value := range values {
		if text, ok := value.(string); ok {
			value = strings.TrimSpace(text)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		category := CategoryOf(key)
		if id := existing[category+"/"+key]; id != "" {
			if _, err := store.Update(ctx, "SystemSetting", id, map[string]any{"setting_value": string(encoded)}); err != nil {
				return err
			}
			continue
		}
		row := map[string]any{
			"id":            uuid.New().String(),
			"category":      category,
			"setting_key":   key,
			"setting_value": string(encoded),
			"data_type":     dataType(value),
			"company_id":    companyID,
		}
		if strings.TrimSpace(tenantID) != "" {
			row["tenant_id"] = tenantID
		}
		if _, err := store.Create(ctx, "SystemSetting", row); err != nil {
			return err
		}
	}
	return nil
}

func dataType(value any) string {
	switch value.(type) {
	case bool:
		return "boolean"
	case string:
		return "string"
	case []ServiceTier, []ShareTier, []LateStep:
		return "json"
	}
	return "number"
}

func intInRange(label string, value any, lo, hi int) error {
	n, ok := intValue(value)
	if !ok || n < lo || n > hi {
		return apperr.Validation(fmt.Sprintf("%s must be a whole number from %d to %d", label, lo, hi))
	}
	return nil
}

func floatInRange(label string, value any, lo, hi float64) error {
	n, ok := floatValue(value)
	if !ok || n < lo || n > hi {
		return apperr.Validation(fmt.Sprintf("%s must be a number from %g to %g", label, lo, hi))
	}
	return nil
}

func intValue(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		if v != math.Trunc(v) || math.Abs(v) > 1e9 {
			return 0, false
		}
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	case json.Number:
		n, err := strconv.Atoi(v.String())
		return n, err == nil
	}
	return 0, false
}

func floatValue(value any) (float64, bool) {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

// DecodeValue decodes a setting_value (jsonb, or JSON text) to a Go value:
// "\"EMP-\"" and "EMP-" both read as EMP-, "48" as 48.
func DecodeValue(raw any) any {
	var text []byte
	switch v := raw.(type) {
	case nil:
		return nil
	case json.RawMessage:
		text = v
	case []byte:
		text = v
	case string:
		text = []byte(v)
	default:
		return raw
	}
	var decoded any
	if err := json.Unmarshal(text, &decoded); err != nil {
		return strings.TrimSpace(string(text))
	}
	if s, ok := decoded.(string); ok {
		// JSON text stored as a jsonb string: "\"48\"" or "\"true\"".
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			return inner
		}
		return s
	}
	return decoded
}
