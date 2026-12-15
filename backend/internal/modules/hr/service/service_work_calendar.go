package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// workCalendar is a company's non-working days: its weekend and its public
// holidays (CompanyHoliday rows).
type workCalendar struct {
	weekend  map[time.Weekday]bool
	holidays map[time.Time]bool
}

func (c workCalendar) isWorkingDay(d time.Time) bool {
	return !c.weekend[d.Weekday()] && !c.holidays[leaveDate(d)]
}

// companyCalendar is the company's weekend plus its holidays in [from, to],
// repeating ones included.
// A holiday lookup failure is returned: counting a holiday as a working day
// would charge leave for it or dock pay for it.
func (s *DefaultService) companyCalendar(ctx context.Context, tenantID, companyID string, from, to time.Time) (workCalendar, error) {
	weekend, err := s.companyWeekendFor(ctx, companyID)
	if err != nil {
		return workCalendar{}, err
	}
	cal := workCalendar{weekend: weekend}
	holidays, err := companyHolidays(ctx, s.deps.CRUD, tenantID, companyID, from, to)
	if err != nil {
		return workCalendar{}, err
	}
	cal.holidays = holidays
	return cal, nil
}

// companyHolidays is the company's holiday dates in [from, to]: one-off
// holidays dated in the range, and every holiday that repeats yearly on its
// month and day in each year of the range from its own year on. A repeating
// 29 February falls only in leap years.
func companyHolidays(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	from, to time.Time,
) (map[time.Time]bool, error) {
	if companyID == "" {
		return nil, nil
	}
	from, to = leaveDate(from), leaveDate(to)
	base := map[string]any{"company_id": companyID, "__skip_total": true, "__full_row": true}
	if tenantID != "" {
		base["tenant_id"] = tenantID
	}
	out := map[time.Time]bool{}
	inRange := func(d time.Time) bool { return !d.Before(from) && !d.After(to) }

	dated := withFilter(base, "holiday_date", map[string]any{"$gte": from.Format("2006-01-02"), "$lte": to.Format("2006-01-02")})
	if err := scanHolidays(ctx, crudPort, companyID, dated, func(h map[string]any, d time.Time) {
		if inRange(d) {
			out[d] = true
		}
	}); err != nil {
		return nil, err
	}

	repeating := withFilter(withFilter(base, "repeats_yearly", true), "holiday_date", map[string]any{"$lte": to.Format("2006-01-02")})
	if err := scanHolidays(ctx, crudPort, companyID, repeating, func(h map[string]any, d time.Time) {
		if !mapBool(h, "repeats_yearly") {
			return
		}
		for year := max(d.Year(), from.Year()); year <= to.Year(); year++ {
			day := time.Date(year, d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
			if day.Month() == d.Month() && inRange(day) {
				out[day] = true
			}
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func scanHolidays(ctx context.Context, crudPort plugincaps.CRUDPort, companyID string, filter map[string]any, visit func(map[string]any, time.Time)) error {
	batch := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "CompanyHoliday", filter, batch, offset)
		if err != nil {
			return fmt.Errorf("list company holidays: %w", err)
		}
		for _, h := range page {
			if mapString(h, "company_id") != companyID {
				continue
			}
			if d, ok := mapDate(h, "holiday_date"); ok {
				visit(h, d)
			}
		}
		if len(page) < int(batch) {
			return nil
		}
	}
}

// companySettings reads companies.settings. A failed lookup is an error:
// guessing the weekend or pay period would miscount leave and pay.
func (s *DefaultService) companySettings(ctx context.Context, companyID string) (map[string]any, error) {
	if companyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", companyID)
	if err != nil {
		return nil, fmt.Errorf("load company settings: %w", err)
	}
	if company == nil {
		return nil, apperr.NotFound("Company", companyID)
	}
	return settingsMap(company["settings"])
}

func settingsMap(settings any) (map[string]any, error) {
	m, err := conv.JSONObject(settings)
	if err != nil {
		return nil, fmt.Errorf("company settings: %w", err)
	}
	return m, nil
}

// Pay frequencies (companies.settings.pay_frequency).
const (
	payMonthly     = "monthly"
	paySemiMonthly = "semi_monthly"
	payBiweekly    = "biweekly"
	payWeekly      = "weekly"
)

// payPeriodSetting is the company's pay period: monthly (calendar month, the
// default), semi_monthly (1st–15th and 16th–month end), or weekly/biweekly
// counted from pay_period_anchor, the first day of any one period.
type payPeriodSetting struct {
	frequency string
	anchor    time.Time
}

// parsePayPeriodSetting reads pay_frequency / pay_period_anchor; ok is false
// when the setting is present but unusable (the calendar month then applies).
func parsePayPeriodSetting(settings map[string]any) (payPeriodSetting, bool) {
	raw, present := settings["pay_frequency"]
	if !present || raw == nil {
		return payPeriodSetting{frequency: payMonthly}, true
	}
	freq, _ := raw.(string)
	switch strings.ToLower(strings.TrimSpace(freq)) {
	case "", payMonthly:
		return payPeriodSetting{frequency: payMonthly}, true
	case paySemiMonthly:
		return payPeriodSetting{frequency: paySemiMonthly}, true
	case payBiweekly, payWeekly:
		anchor, ok := mapDate(settings, "pay_period_anchor")
		if !ok {
			return payPeriodSetting{frequency: payMonthly}, false
		}
		return payPeriodSetting{frequency: strings.ToLower(strings.TrimSpace(freq)), anchor: anchor}, true
	}
	return payPeriodSetting{frequency: payMonthly}, false
}

// periodFor is the inclusive pay period containing day.
func (p payPeriodSetting) periodFor(day time.Time) (time.Time, time.Time) {
	day = leaveDate(day)
	switch p.frequency {
	case paySemiMonthly:
		if day.Day() <= 15 {
			first := monthStart(day)
			return first, first.AddDate(0, 0, 14)
		}
		return monthStart(day).AddDate(0, 0, 15), monthEnd(day)
	case payWeekly, payBiweekly:
		length := 7
		if p.frequency == payBiweekly {
			length = 14
		}
		offset := int(day.Sub(p.anchor).Hours() / 24)
		n := offset / length
		if offset < 0 && offset%length != 0 {
			n--
		}
		start := p.anchor.AddDate(0, 0, n*length)
		return start, start.AddDate(0, 0, length-1)
	}
	return monthStart(day), monthEnd(day)
}

// companyPayPeriod reads the company's pay period setting.
func (s *DefaultService) companyPayPeriod(ctx context.Context, companyID string) (payPeriodSetting, error) {
	settings, err := s.companySettings(ctx, companyID)
	if err != nil {
		return payPeriodSetting{}, err
	}
	p, ok := parsePayPeriodSetting(settings)
	if !ok {
		return payPeriodSetting{}, apperr.Validation("the company's pay period setting is invalid; weekly and biweekly pay need a pay_period_anchor date")
	}
	return p, nil
}
