package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// employeeNumberSeries is the company's document series of employee numbers.
const employeeNumberSeries = "employee"

// hrSettings reads the company's HR & payroll settings (defaults on a
// missing or bad value).
func (s *DefaultService) hrSettings(ctx context.Context, companyID string) (hrsettings.Settings, error) {
	settings, err := hrsettings.Load(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return settings, fmt.Errorf("read the company's HR settings: %w", err)
	}
	return settings, nil
}

// GetHRSettings returns the caller's company settings as the server applies
// them: one place holds every default.
func (s *DefaultService) GetHRSettings(ctx context.Context, _ types.GetHRSettingsRequest) (*types.HRSettings, error) {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return nil, err
	}
	if company == nil {
		return nil, apperr.NotFound("Company", scope.CompanyID)
	}
	companySettings, err := settingsMap(company["settings"])
	if err != nil {
		return nil, err
	}
	weekend, ok := parseWeekendDays(companySettings)
	if companySettings["weekend_days"] == nil || !ok {
		weekend = defaultWeekend
	}
	period, ok := parsePayPeriodSetting(companySettings)
	if !ok {
		period = payPeriodSetting{frequency: payMonthly}
	}
	hr, err := s.hrSettings(ctx, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.HRSettings{
		WeekendDays:          weekendNames(weekend),
		PayFrequency:         period.frequency,
		EmployeeNumberAuto:   hr.EmployeeNumberAuto,
		EmployeeNumberPrefix: hr.EmployeeNumberPrefix,
		EmployeeNumberDigits: hr.EmployeeNumberDigits,
		LeaveManagerHours:    hr.LeaveManagerHours,
		WorkdayStart:         hr.WorkdayStart,
		LateGraceMinutes:     hr.LateGraceMinutes,
		PayDay:               hr.PayDay,
		UnpaidLeaveDayBasis:  hr.UnpaidLeaveDayBasis,
		OvertimeEnabled:      hr.OvertimeEnabled,
		OvertimeAfterHours:   hr.OvertimeAfterHours,
		OvertimeMultiplier:   hr.OvertimeMultiplier,
		EnforcePayPeriod:     hr.EnforcePayPeriod,
		StandardDailyHours:   hr.StandardDailyHours,
		HourlyHolidayPay:     hr.HourlyHolidayPay,
		StaffLoanRequests:    hr.StaffLoanRequests,

		CommissionWithPayroll: hr.CommissionWithPayroll,
		CommissionPayName:     hr.CommissionPayName,
		CommissionTaxable:     hr.CommissionTaxable,

		Timezone: strings.TrimSpace(conv.AsString(company["timezone"])),
		Currency: strings.TrimSpace(conv.AsString(company["currency"])),
		CanEdit:  s.authorizationPort().CheckPermission(ctx, "hr", plugincaps.ActionConfigure) == nil,
	}
	showTimePaySettings(out, hr.TimePay)
	showLeavingSettings(out, hr.Leaving)
	if !period.anchor.IsZero() {
		out.PayPeriodAnchor = period.anchor.Format(time.DateOnly)
	}
	if next, err := s.peekEmployeeNumber(ctx, scope.TenantID, scope.CompanyID); err == nil {
		out.NextEmployeeNumber = hr.EmployeeNumber(next)
		out.NextEmployeeSequence = next
	}
	return out, nil
}

func showTimePaySettings(out *types.HRSettings, t hrsettings.TimePay) {
	day := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return at.Format(time.DateOnly)
	}
	out.OvertimeWeeklyAfter, out.OvertimeRestDayMultiplier, out.OvertimeHolidayMultiplier = t.OvertimeWeeklyAfter, t.OvertimeRestDayMultiplier, t.OvertimeHolidayMultiplier
	out.OvertimeSalariedFrom, out.OvertimeMonthHours, out.OvertimeTimesheetRule = day(t.OvertimeSalariedFrom), t.OvertimeMonthHours, t.OvertimeTimesheetRule
	out.AbsenceDeductionFrom, out.LateDeductionFrom = day(t.AbsenceDeductionFrom), day(t.LateDeductionFrom)
	out.LateDeductionSteps = append([]hrsettings.LateStep{}, t.LateDeductionSteps...)
}

func showLeavingSettings(out *types.HRSettings, l hrsettings.Leaving) {
	out.LeavingMonthDays, out.LeavingLeaveTaxable = l.LeavingMonthDays, l.LeavingLeaveTaxable
	out.EndOfServiceTiers = append([]hrsettings.ServiceTier{}, l.ServiceTiers...)
	out.EndOfServiceResignedTiers = append([]hrsettings.ShareTier{}, l.ServiceResignedTiers...)
	out.EndOfServiceMinYears, out.EndOfServiceMaxMonths = l.ServiceMinYears, l.ServiceMaxMonths
	out.EndOfServiceWholeYearsOnly, out.EndOfServiceTaxable = l.ServiceWholeYears, l.ServiceTaxable
}

// UpdateHRSettings saves the settings the request names, all or none. The
// weekend and the pay period are company columns; the rest are hr and
// payroll setting rows. Saving needs hr:configure (the function's gate), not
// company edit: HR runs its own settings.
func (s *DefaultService) UpdateHRSettings(ctx context.Context, req types.UpdateHRSettingsRequest) (*types.HRSettings, error) {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	values := hrSettingValues(req)
	for key, value := range values {
		if err := hrsettings.Validate(key, value); err != nil {
			return nil, err
		}
	}
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.saveWorkWeek(txCtx, scope.CompanyID, req); err != nil {
			return err
		}
		if err := hrsettings.Save(txCtx, s.deps.CRUD, scope.TenantID, scope.CompanyID, values); err != nil {
			return err
		}
		saved, err := hrsettings.Load(txCtx, s.deps.CRUD, scope.CompanyID)
		if err != nil {
			return err
		}
		return saved.Complete()
	})
	if err != nil {
		return nil, err
	}
	return s.GetHRSettings(ctx, types.GetHRSettingsRequest{})
}

func hrSettingValues(req types.UpdateHRSettingsRequest) map[string]any {
	values := map[string]any{}
	put := func(key string, present bool, value any) {
		if present {
			values[key] = value
		}
	}
	put(hrsettings.KeyEmployeeNumberAuto, req.EmployeeNumberAuto != nil, deref(req.EmployeeNumberAuto))
	put(hrsettings.KeyEmployeeNumberPrefix, req.EmployeeNumberPrefix != nil, deref(req.EmployeeNumberPrefix))
	put(hrsettings.KeyEmployeeNumberDigits, req.EmployeeNumberDigits != nil, deref(req.EmployeeNumberDigits))
	put(hrsettings.KeyLeaveManagerHours, req.LeaveManagerHours != nil, deref(req.LeaveManagerHours))
	put(hrsettings.KeyWorkdayStart, req.WorkdayStart != nil, deref(req.WorkdayStart))
	put(hrsettings.KeyLateGraceMinutes, req.LateGraceMinutes != nil, deref(req.LateGraceMinutes))
	put(hrsettings.KeyPayDay, req.PayDay != nil, deref(req.PayDay))
	put(hrsettings.KeyUnpaidLeaveDayBasis, req.UnpaidLeaveDayBasis != nil, deref(req.UnpaidLeaveDayBasis))
	put(hrsettings.KeyOvertimeEnabled, req.OvertimeEnabled != nil, deref(req.OvertimeEnabled))
	put(hrsettings.KeyOvertimeAfterHours, req.OvertimeAfterHours != nil, deref(req.OvertimeAfterHours))
	put(hrsettings.KeyOvertimeMultiplier, req.OvertimeMultiplier != nil, deref(req.OvertimeMultiplier))
	put(hrsettings.KeyEnforcePayPeriod, req.EnforcePayPeriod != nil, deref(req.EnforcePayPeriod))
	put(hrsettings.KeyStandardDailyHours, req.StandardDailyHours != nil, deref(req.StandardDailyHours))
	put(hrsettings.KeyHourlyHolidayPay, req.HourlyHolidayPay != nil, deref(req.HourlyHolidayPay))
	put(hrsettings.KeyStaffLoanRequests, req.StaffLoanRequests != nil, deref(req.StaffLoanRequests))
	put(hrsettings.KeyCommissionWithPayroll, req.CommissionWithPayroll != nil, deref(req.CommissionWithPayroll))
	put(hrsettings.KeyCommissionPayName, req.CommissionPayName != nil, strings.TrimSpace(deref(req.CommissionPayName)))
	put(hrsettings.KeyCommissionTaxable, req.CommissionTaxable != nil, deref(req.CommissionTaxable))
	put(hrsettings.KeyOvertimeWeeklyAfter, req.OvertimeWeeklyAfter != nil, deref(req.OvertimeWeeklyAfter))
	put(hrsettings.KeyOvertimeRestDayMultiplier, req.OvertimeRestDayMultiplier != nil, deref(req.OvertimeRestDayMultiplier))
	put(hrsettings.KeyOvertimeHolidayMultiplier, req.OvertimeHolidayMultiplier != nil, deref(req.OvertimeHolidayMultiplier))
	put(hrsettings.KeyOvertimeSalariedFrom, req.OvertimeSalariedFrom != nil, strings.TrimSpace(deref(req.OvertimeSalariedFrom)))
	put(hrsettings.KeyOvertimeMonthHours, req.OvertimeMonthHours != nil, deref(req.OvertimeMonthHours))
	put(hrsettings.KeyOvertimeTimesheetRule, req.OvertimeTimesheetRule != nil, deref(req.OvertimeTimesheetRule))
	put(hrsettings.KeyAbsenceDeductionFrom, req.AbsenceDeductionFrom != nil, strings.TrimSpace(deref(req.AbsenceDeductionFrom)))
	put(hrsettings.KeyLateDeductionFrom, req.LateDeductionFrom != nil, strings.TrimSpace(deref(req.LateDeductionFrom)))
	put(hrsettings.KeyLateDeductionSteps, req.LateDeductionSteps != nil, deref(req.LateDeductionSteps))
	put(hrsettings.KeyLeavingMonthDays, req.LeavingMonthDays != nil, deref(req.LeavingMonthDays))
	put(hrsettings.KeyLeavingLeaveTaxable, req.LeavingLeaveTaxable != nil, deref(req.LeavingLeaveTaxable))
	put(hrsettings.KeyServiceTiers, req.EndOfServiceTiers != nil, deref(req.EndOfServiceTiers))
	put(hrsettings.KeyServiceResignedTiers, req.EndOfServiceResignedTiers != nil, deref(req.EndOfServiceResignedTiers))
	put(hrsettings.KeyServiceMinYears, req.EndOfServiceMinYears != nil, deref(req.EndOfServiceMinYears))
	put(hrsettings.KeyServiceMaxMonths, req.EndOfServiceMaxMonths != nil, deref(req.EndOfServiceMaxMonths))
	put(hrsettings.KeyServiceWholeYears, req.EndOfServiceWholeYearsOnly != nil, deref(req.EndOfServiceWholeYearsOnly))
	put(hrsettings.KeyServiceTaxable, req.EndOfServiceTaxable != nil, deref(req.EndOfServiceTaxable))
	return values
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// saveWorkWeek merges the weekend and the pay period into companies.settings
// (re-read in the transaction, so keys saved elsewhere are kept), validated
// by the rules the work calendar reads them with.
func (s *DefaultService) saveWorkWeek(ctx context.Context, companyID string, req types.UpdateHRSettingsRequest) error {
	if req.WeekendDays == nil && req.PayFrequency == nil && req.PayPeriodAnchor == nil {
		return nil
	}
	current, err := s.companySettings(ctx, companyID)
	if err != nil {
		return err
	}
	merged := map[string]any{}
	for k, v := range current {
		merged[k] = v
	}
	if req.WeekendDays != nil {
		days := make([]any, 0, len(*req.WeekendDays))
		for _, d := range *req.WeekendDays {
			days = append(days, strings.ToLower(strings.TrimSpace(d)))
		}
		weekend, ok := parseWeekendDays(map[string]any{"weekend_days": days})
		if !ok {
			return apperr.Validation("weekend days are day names, and at least one day of the week must be a working day")
		}
		names := []any{}
		for _, d := range weekendNames(weekend) {
			names = append(names, d)
		}
		merged["weekend_days"] = names
	}
	if req.PayFrequency != nil {
		merged["pay_frequency"] = strings.ToLower(strings.TrimSpace(*req.PayFrequency))
	}
	if req.PayPeriodAnchor != nil {
		merged["pay_period_anchor"] = strings.TrimSpace(*req.PayPeriodAnchor)
	}
	period, ok := parsePayPeriodSetting(merged)
	if !ok {
		return apperr.Validation("the pay period is monthly, semi_monthly, biweekly or weekly; weekly and every-two-weeks pay need the date one period starts on")
	}
	merged["pay_frequency"] = period.frequency
	if period.anchor.IsZero() {
		delete(merged, "pay_period_anchor")
	} else {
		merged["pay_period_anchor"] = period.anchor.Format(time.DateOnly)
	}
	company, err := s.deps.CRUD.Update(ctx, "Company", companyID, map[string]any{"settings": merged})
	if err != nil {
		return err
	}
	return crud.PublishUpdated(ctx, "Company", companyID, nil, company)
}

// weekendNames lists the weekend as lowercase day names, Sunday first.
func weekendNames(weekend map[time.Weekday]bool) []string {
	out := []string{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		if weekend[d] {
			out = append(out, strings.ToLower(d.String()))
		}
	}
	return out
}

func (s *DefaultService) peekEmployeeNumber(ctx context.Context, tenantID, companyID string) (int64, error) {
	if s.deps.DB == nil && db.TxFromContext(ctx) == nil {
		return 0, apperr.Internal("employee numbering has no database", nil)
	}
	return docnumber.Peek(ctx, s.deps.DB, tenantID, companyID, employeeNumberSeries)
}

// nextEmployeeNumber is the next number of the company's employee series
// not already used by an employee (one typed by hand, say).
var nextEmployeeNumber = func(ctx context.Context, s *DefaultService, tenantID, companyID string) (int64, error) {
	return docnumber.Next(ctx, s.deps.DB, tenantID, companyID, employeeNumberSeries)
}

// fillEmployeeNumber numbers a new employee saved without one when the
// company numbers employees automatically: prefix plus the series' next
// number, skipping numbers already taken.
func (s *DefaultService) fillEmployeeNumber(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(conv.AsString(data["employee_number"])) != "" {
		return nil
	}
	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" {
		companyID = scope.CompanyID
	}
	tenantID := strings.TrimSpace(conv.AsString(data["tenant_id"]))
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	if companyID == "" || tenantID == "" {
		return nil
	}
	settings, err := s.hrSettings(ctx, companyID)
	if err != nil {
		return err
	}
	if !settings.EmployeeNumberAuto {
		return nil
	}
	for attempt := 0; attempt < 100; attempt++ {
		n, err := nextEmployeeNumber(ctx, s, tenantID, companyID)
		if err != nil {
			return err
		}
		number := settings.EmployeeNumber(n)
		taken, err := s.employeeNumberTaken(ctx, companyID, number)
		if err != nil {
			return err
		}
		if !taken {
			data["employee_number"] = number
			return nil
		}
	}
	return apperr.Conflict("could not find a free employee number; type one in")
}

func (s *DefaultService) employeeNumberTaken(ctx context.Context, companyID, number string) (bool, error) {
	rows, _, err := s.deps.CRUD.List(ctx, "Employee", map[string]any{
		"company_id": companyID, "employee_number": number, "include_archived": true, "__skip_total": true,
	}, 5, 0)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if strings.EqualFold(strings.TrimSpace(conv.AsString(row["employee_number"])), number) {
			return true, nil
		}
	}
	return false, nil
}
