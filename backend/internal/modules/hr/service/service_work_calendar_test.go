package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func seedHoliday(repo *testutil.MockEntityRepository, id, companyID, date string) {
	repo.Seed("CompanyHoliday", map[string]any{"id": id, "tenant_id": "tenant-test", "company_id": companyID, "name": "Holiday " + date, "holiday_date": date})
}

func TestLeaveDays_ExcludeCompanyHolidays(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	// Sun 5 – Tue 7 July 2026; Monday 6 July is a holiday. Another company's
	// holiday on the 7th does not count.
	seedHoliday(repo, "h1", "company-test", "2026-07-06")
	seedHoliday(repo, "h2", "other-company", "2026-07-07")
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "annual",
		"start_date": day(2026, 7, 5), "end_date": day(2026, 7, 7),
	})
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "lb", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "leave_type_id": "annual", "year": 2026, "balance": 10.0, "used_days": 0.0,
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)

	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{
		EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 6), EndDate: day(2026, 7, 6),
	}); err == nil {
		t.Fatal("a request covering only a company holiday was accepted")
	}
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "LeaveBalance", "lb")
	if err != nil || row["balance"] != 8.0 {
		t.Fatalf("balance = %v (%v), want 8 (Sunday and Tuesday; Monday is a holiday)", row["balance"], err)
	}
}

// Payroll reads the company calendar through HR (plugincaps.HRCalendarPort):
// a holiday is not a working day there.
func TestCompanyWorkCalendar_HolidayIsNotAWorkingDay(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	seedHoliday(repo, "h", "company-test", "2026-06-09")
	svc := newLeaveTestService(repo).(*DefaultService)
	cal, err := svc.CompanyWorkCalendar(testutil.AdminContext(t), "tenant-test", "company-test", day(2026, 6, 1), day(2026, 6, 30))
	if err != nil {
		t.Fatal(err)
	}
	if cal.IsWorkingDay(day(2026, 6, 9)) || !cal.IsWorkingDay(day(2026, 6, 8)) || cal.IsWorkingDay(day(2026, 6, 12)) {
		t.Fatalf("calendar = %+v: want the 9th (holiday) and Friday the 12th off, Monday the 8th on", cal)
	}
}

func TestPayPeriodSetting(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name     string
		settings map[string]any
		day      string
		from, to string
		ok       bool
	}{
		{"unset is the calendar month", nil, "2026-02-14", "2026-02-01", "2026-02-28", true},
		{"monthly", map[string]any{"pay_frequency": "monthly"}, "2026-09-30", "2026-09-01", "2026-09-30", true},
		{"semi-monthly first half", map[string]any{"pay_frequency": "semi_monthly"}, "2026-09-15", "2026-09-01", "2026-09-15", true},
		{"semi-monthly second half", map[string]any{"pay_frequency": "semi_monthly"}, "2026-02-16", "2026-02-16", "2026-02-28", true},
		{"semi-monthly second half, leap February", map[string]any{"pay_frequency": "semi_monthly"}, "2028-02-29", "2028-02-16", "2028-02-29", true},
		{"monthly, leap February", map[string]any{"pay_frequency": "monthly"}, "2028-02-01", "2028-02-01", "2028-02-29", true},
		{"monthly, 31-day month end", map[string]any{"pay_frequency": "monthly"}, "2026-12-31", "2026-12-01", "2026-12-31", true},
		{"biweekly across a leap day", map[string]any{"pay_frequency": "biweekly", "pay_period_anchor": "2028-02-20"}, "2028-03-05", "2028-03-05", "2028-03-18", true},
		{"biweekly period containing the leap day", map[string]any{"pay_frequency": "biweekly", "pay_period_anchor": "2028-02-20"}, "2028-02-29", "2028-02-20", "2028-03-04", true},
		{"weekly far before the anchor", map[string]any{"pay_frequency": "weekly", "pay_period_anchor": "2026-09-06"}, "2025-12-31", "2025-12-28", "2026-01-03", true},
		{"biweekly after the anchor", map[string]any{"pay_frequency": "biweekly", "pay_period_anchor": "2026-09-06"}, "2026-09-21", "2026-09-20", "2026-10-03", true},
		{"biweekly before the anchor", map[string]any{"pay_frequency": "biweekly", "pay_period_anchor": "2026-09-06"}, "2026-09-05", "2026-08-23", "2026-09-05", true},
		{"weekly on the anchor", map[string]any{"pay_frequency": "weekly", "pay_period_anchor": "2026-09-06"}, "2026-09-06", "2026-09-06", "2026-09-12", true},
		{"biweekly without anchor falls back", map[string]any{"pay_frequency": "biweekly"}, "2026-09-21", "2026-09-01", "2026-09-30", false},
		{"unknown frequency falls back", map[string]any{"pay_frequency": "quarterly"}, "2026-09-21", "2026-09-01", "2026-09-30", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, ok := parsePayPeriodSetting(c.settings)
			if ok != c.ok {
				t.Fatalf("ok = %v, want %v", ok, c.ok)
			}
			from, to := p.periodFor(d(c.day))
			if !from.Equal(d(c.from)) || !to.Equal(d(c.to)) {
				t.Fatalf("period = %s – %s, want %s – %s", from.Format("2006-01-02"), to.Format("2006-01-02"), c.from, c.to)
			}
		})
	}
}
