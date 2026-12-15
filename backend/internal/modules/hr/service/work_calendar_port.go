package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// CompanyWorkCalendar is the company's weekend and holidays in [from, to]
// (plugincaps.HRCalendarPort): payroll counts unpaid leave on the working
// days leave is charged on.
func (s *DefaultService) CompanyWorkCalendar(ctx context.Context, tenantID, companyID string, from, to time.Time) (plugincaps.WorkCalendar, error) {
	cal, err := s.companyCalendar(ctx, tenantID, companyID, from, to)
	if err != nil {
		return plugincaps.WorkCalendar{}, err
	}
	return plugincaps.WorkCalendar{Weekend: cal.weekend, Holidays: cal.holidays}, nil
}

// CompanyPayPeriod is the company's pay period containing day
// (plugincaps.HRCalendarPort): payroll checks a run against it.
func (s *DefaultService) CompanyPayPeriod(ctx context.Context, _ string, companyID string, day time.Time) (time.Time, time.Time, error) {
	period, err := s.companyPayPeriod(ctx, companyID)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	start, end := period.periodFor(day)
	return start, end, nil
}

var _ plugincaps.HRCalendarPort = (*DefaultService)(nil)
