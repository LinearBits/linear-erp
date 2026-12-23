package types

import "github.com/LinearBits/linear-erp/internal/platform/hrsettings"

// HRSettings is the company's HR & payroll settings page (getHRSettings):
// every value as the server applies it, defaults filled in.
type HRSettings struct {
	// Work week (companies.settings).
	WeekendDays     []string `json:"weekend_days"`
	PayFrequency    string   `json:"pay_frequency"`
	PayPeriodAnchor string   `json:"pay_period_anchor"`

	// Employee numbers.
	EmployeeNumberAuto   bool   `json:"employee_number_auto"`
	EmployeeNumberPrefix string `json:"employee_number_prefix"`
	EmployeeNumberDigits int    `json:"employee_number_digits"`
	// NextEmployeeNumber is the number the next new employee gets when
	// automatic numbering is on.
	NextEmployeeNumber string `json:"next_employee_number"`
	// NextEmployeeSequence is the series' next value (for a preview while
	// the prefix or digits are edited).
	NextEmployeeSequence int64 `json:"next_employee_sequence"`

	// Leave and attendance.
	LeaveManagerHours int    `json:"leave_manager_hours"`
	WorkdayStart      string `json:"workday_start"`
	LateGraceMinutes  int    `json:"late_grace_minutes"`

	// Payroll.
	PayDay              int     `json:"pay_day"`
	UnpaidLeaveDayBasis string  `json:"unpaid_leave_day_basis"`
	OvertimeEnabled     bool    `json:"overtime_enabled"`
	OvertimeAfterHours  float64 `json:"overtime_after_hours"`
	OvertimeMultiplier  float64 `json:"overtime_multiplier"`
	EnforcePayPeriod    bool    `json:"enforce_pay_period"`
	StandardDailyHours  float64 `json:"standard_daily_hours"`
	HourlyHolidayPay    string  `json:"hourly_holiday_pay"`
	StaffLoanRequests   bool    `json:"staff_loan_requests"`

	// Extra hours, absence and lateness. A day is YYYY-MM-DD, "" for off.
	OvertimeWeeklyAfter       float64               `json:"overtime_weekly_after_hours"`
	OvertimeRestDayMultiplier float64               `json:"overtime_rest_day_multiplier"`
	OvertimeHolidayMultiplier float64               `json:"overtime_holiday_multiplier"`
	OvertimeSalariedFrom      string                `json:"overtime_salaried_from"`
	OvertimeMonthHours        float64               `json:"overtime_month_hours"`
	OvertimeTimesheetRule     bool                  `json:"overtime_timesheet_rule"`
	AbsenceDeductionFrom      string                `json:"absence_deduction_from"`
	LateDeductionFrom         string                `json:"late_deduction_from"`
	LateDeductionSteps        []hrsettings.LateStep `json:"late_deduction_steps"`

	// Leavers (final settlements).
	LeavingMonthDays           float64                  `json:"leaving_month_days"`
	LeavingLeaveTaxable        bool                     `json:"leaving_leave_taxable"`
	EndOfServiceTiers          []hrsettings.ServiceTier `json:"end_of_service_tiers"`
	EndOfServiceResignedTiers  []hrsettings.ShareTier   `json:"end_of_service_resigned_tiers"`
	EndOfServiceMinYears       float64                  `json:"end_of_service_min_years"`
	EndOfServiceMaxMonths      float64                  `json:"end_of_service_max_months"`
	EndOfServiceWholeYearsOnly bool                     `json:"end_of_service_whole_years"`
	EndOfServiceTaxable        bool                     `json:"end_of_service_taxable"`

	// Sales commission paid with payroll.
	CommissionWithPayroll bool   `json:"commission_with_payroll"`
	CommissionPayName     string `json:"commission_pay_name"`
	CommissionTaxable     bool   `json:"commission_taxable"`

	// Shown, edited on the company profile.
	Timezone string `json:"timezone"`
	Currency string `json:"currency"`
	// CanEdit: the caller may save these settings (hr:configure).
	CanEdit bool `json:"can_edit"`
}

// UpdateHRSettingsRequest saves the settings it names (updateHRSettings);
// an omitted field keeps its value.
type UpdateHRSettingsRequest struct {
	WeekendDays     *[]string `json:"weekend_days,omitempty"`
	PayFrequency    *string   `json:"pay_frequency,omitempty"`
	PayPeriodAnchor *string   `json:"pay_period_anchor,omitempty"`

	EmployeeNumberAuto   *bool   `json:"employee_number_auto,omitempty"`
	EmployeeNumberPrefix *string `json:"employee_number_prefix,omitempty"`
	EmployeeNumberDigits *int    `json:"employee_number_digits,omitempty"`

	LeaveManagerHours *int    `json:"leave_manager_hours,omitempty"`
	WorkdayStart      *string `json:"workday_start,omitempty"`
	LateGraceMinutes  *int    `json:"late_grace_minutes,omitempty"`

	PayDay              *int     `json:"pay_day,omitempty"`
	UnpaidLeaveDayBasis *string  `json:"unpaid_leave_day_basis,omitempty"`
	OvertimeEnabled     *bool    `json:"overtime_enabled,omitempty"`
	OvertimeAfterHours  *float64 `json:"overtime_after_hours,omitempty"`
	OvertimeMultiplier  *float64 `json:"overtime_multiplier,omitempty"`
	EnforcePayPeriod    *bool    `json:"enforce_pay_period,omitempty"`
	StandardDailyHours  *float64 `json:"standard_daily_hours,omitempty"`
	HourlyHolidayPay    *string  `json:"hourly_holiday_pay,omitempty"`
	StaffLoanRequests   *bool    `json:"staff_loan_requests,omitempty"`

	OvertimeWeeklyAfter       *float64               `json:"overtime_weekly_after_hours,omitempty"`
	OvertimeRestDayMultiplier *float64               `json:"overtime_rest_day_multiplier,omitempty"`
	OvertimeHolidayMultiplier *float64               `json:"overtime_holiday_multiplier,omitempty"`
	OvertimeSalariedFrom      *string                `json:"overtime_salaried_from,omitempty"`
	OvertimeMonthHours        *float64               `json:"overtime_month_hours,omitempty"`
	OvertimeTimesheetRule     *bool                  `json:"overtime_timesheet_rule,omitempty"`
	AbsenceDeductionFrom      *string                `json:"absence_deduction_from,omitempty"`
	LateDeductionFrom         *string                `json:"late_deduction_from,omitempty"`
	LateDeductionSteps        *[]hrsettings.LateStep `json:"late_deduction_steps,omitempty"`

	CommissionWithPayroll *bool   `json:"commission_with_payroll,omitempty"`
	CommissionPayName     *string `json:"commission_pay_name,omitempty"`
	CommissionTaxable     *bool   `json:"commission_taxable,omitempty"`

	LeavingMonthDays           *float64                  `json:"leaving_month_days,omitempty"`
	LeavingLeaveTaxable        *bool                     `json:"leaving_leave_taxable,omitempty"`
	EndOfServiceTiers          *[]hrsettings.ServiceTier `json:"end_of_service_tiers,omitempty"`
	EndOfServiceResignedTiers  *[]hrsettings.ShareTier   `json:"end_of_service_resigned_tiers,omitempty"`
	EndOfServiceMinYears       *float64                  `json:"end_of_service_min_years,omitempty"`
	EndOfServiceMaxMonths      *float64                  `json:"end_of_service_max_months,omitempty"`
	EndOfServiceWholeYearsOnly *bool                     `json:"end_of_service_whole_years,omitempty"`
	EndOfServiceTaxable        *bool                     `json:"end_of_service_taxable,omitempty"`
}

// GetHRSettingsRequest reads the caller's company settings.
type GetHRSettingsRequest struct{}
