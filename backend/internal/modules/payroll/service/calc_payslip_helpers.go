package service

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// payrollPeriod is the inclusive pay period a run covers. Employee salaries
// and fixed salary components are monthly amounts; the period converts them
// to the amount earned in the period and annualizes taxable pay so the
// (annual) bracket table applies at the right scale.
type payrollPeriod struct {
	start, end time.Time
}

func parsePayrollPeriod(startRaw, endRaw string) (payrollPeriod, error) {
	start, err := time.Parse("2006-01-02", strings.TrimSpace(startRaw))
	if err != nil {
		return payrollPeriod{}, fmt.Errorf("period_start must be a YYYY-MM-DD date")
	}
	end, err := time.Parse("2006-01-02", strings.TrimSpace(endRaw))
	if err != nil {
		return payrollPeriod{}, fmt.Errorf("period_end must be a YYYY-MM-DD date")
	}
	if end.Before(start) {
		return payrollPeriod{}, fmt.Errorf("period_end must be on or after period_start")
	}
	return payrollPeriod{start: start, end: end}, nil
}

// days is the inclusive number of calendar days in [from, to].
func inclusiveDays(from, to time.Time) int {
	if to.Before(from) {
		return 0
	}
	return int(to.Sub(from).Hours()/24+0.5) + 1
}

func (p payrollPeriod) days() int { return inclusiveDays(p.start, p.end) }

// months is the number of salary months the period covers: whole months
// (1 Jan–31 Jan, or 26 Jan–25 Feb) count exactly, anything else by its share
// of an average month.
func (p payrollPeriod) months() float64 {
	next := p.end.AddDate(0, 0, 1)
	n := (next.Year()*12 + int(next.Month())) - (p.start.Year()*12 + int(p.start.Month()))
	if n > 0 && p.start.AddDate(0, n, 0).Equal(next) {
		return float64(n)
	}
	return float64(p.days()) * 12 / 365
}

// employedWindow is the part of the period between the employee's hire_date
// and termination_date (empty when to is before from).
func (p payrollPeriod) employedWindow(emp map[string]any) (time.Time, time.Time) {
	from, to := p.start, p.end
	if hired, ok := mapDate(emp, "hire_date"); ok && hired.After(from) {
		from = hired
	}
	if left, ok := mapDate(emp, "termination_date"); ok && left.Before(to) {
		to = left
	}
	return from, to
}

// employedFraction is the share of the period the employee was employed,
// from hire_date through termination_date.
func (p payrollPeriod) employedFraction(emp map[string]any) float64 {
	from, to := p.employedWindow(emp)
	total := p.days()
	if total <= 0 {
		return 0
	}
	return float64(inclusiveDays(from, to)) / float64(total)
}

func mapDate(m map[string]any, key string) (time.Time, bool) {
	switch t := m[key].(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
	case string:
		raw := strings.TrimSpace(t)
		if len(raw) >= 10 {
			if d, err := time.Parse("2006-01-02", raw[:10]); err == nil {
				return d, true
			}
		}
	}
	return time.Time{}, false
}

// yearToDate is an employee's taxable pay and tax withheld so far in the tax
// year; oneOff is the part of taxable that came from pay items. from and to
// are the first and last day their regular pay of the year covered.
type yearToDate struct {
	taxable, tax, oneOff float64
	from, to             time.Time
	// firstEnd is the last day paid by the first of them.
	firstEnd time.Time
}

// yearMonths is the number of months from day from through day to: each day
// counts as its share of its month, so whole months count exactly.
func yearMonths(from, to time.Time) float64 {
	var months float64
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		months += 1 / float64(time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day())
	}
	return months
}

func mapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

// mapFloatOK reads a numeric map value, distinguishing a missing/nil value
// (ok=true, f=0) from a present-but-non-numeric value (ok=false). Money-
// affecting reads (salary, component rate/amount) use this so corrupt data is
// detected rather than silently coerced to 0. Driver numeric types
// (json.Number, decimals, pgtype.Numeric) are parsed from their text form.
func mapFloatOK(m map[string]any, key string) (f float64, ok bool) {
	if m == nil {
		return 0, true
	}
	v, exists := m[key]
	if !exists || v == nil {
		return 0, true
	}
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		parsed, err := t.Float64()
		return parsed, err == nil
	case string:
		return parseMoneyText(t)
	case interface{ Float64Value() (pgtype.Float8, error) }:
		f8, err := t.Float64Value()
		if err != nil {
			return 0, false
		}
		if !f8.Valid {
			return 0, true
		}
		return f8.Float64, true
	case fmt.Stringer:
		return parseMoneyText(t.String())
	default:
		return parseMoneyText(fmt.Sprint(t))
	}
}

func parseMoneyText(raw string) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func mapBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true") || t == "1"
	default:
		return false
	}
}
