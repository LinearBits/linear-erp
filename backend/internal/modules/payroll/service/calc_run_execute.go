package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// payrollRunRef is a run to calculate: its company and the period it pays.
type payrollRunRef struct {
	id, tenantID, companyID string
	periodStart, periodEnd  string
	currency                string
	runType                 string
	employeeIDs             []string // who a final or off-cycle run is limited to
}

// calculatePayrollRun calculates a run's payslips and moves the run to
// "calculated" for approval.
func (s *Service) calculatePayrollRun(ctx context.Context, run payrollRunRef) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.calculatePayrollRun")
	defer span.End()

	runID, tenantID, companyID := run.id, run.tenantID, run.companyID
	ctx = payrollCompanyContext(ctx, tenantID, companyID)
	periodStart, periodEnd, currency := run.periodStart, run.periodEnd, run.currency
	inputs := payrollInputs{decimals: money.Decimals(currency), itemsOnly: run.runType == types.RunTypeOffCycle}

	crudPort := s.deps.CRUD
	period, err := parsePayrollPeriod(periodStart, periodEnd)
	if err != nil {
		return err
	}

	// The full row: a listed employee carries no hire or termination date,
	// salary type or hourly rate, which proration and hourly pay read.
	// Archived employees too: only a leaver is archived, and a leaver is paid
	// up to their termination_date (nothing once it is before the period).
	employeeFilter := map[string]any{"company_id": companyID, "__full_row": true, "include_archived": true}
	componentFilter := map[string]any{"company_id": companyID, "is_active": true}
	if tenantID != "" {
		employeeFilter["tenant_id"] = tenantID
		componentFilter["tenant_id"] = tenantID
	}

	var employees []map[string]any
	for page := int32(1); page > 0; page++ {
		batch, _, err := crudPort.List(ctx, "Employee", employeeFilter, 100, (page-1)*100)
		if err != nil {
			return err
		}
		employees = append(employees, batch...)
		if len(batch) == 0 || len(batch) < 100 {
			break
		}
	}
	if employees, err = chosenEmployees(employees, run.employeeIDs, run.runType, period); err != nil {
		return err
	}

	paySegments, err := loadPaySegments(ctx, s.deps.DB, tenantID, companyID, "")
	if err != nil {
		return payrollInputError{"Pay changes could not be loaded", err}
	}
	employees = withPaySegments(employees, paySegments, period)

	const componentPageSize int32 = 100
	const maxSalaryComponents = 2000
	var components []map[string]any
	for {
		if len(components) >= maxSalaryComponents {
			return fmt.Errorf("salary component list exceeded %d-row safety limit", maxSalaryComponents)
		}
		batch, total, err := crudPort.List(ctx, "SalaryComponent", componentFilter, componentPageSize, int32(len(components)))
		if err != nil {
			return err
		}
		if total > int64(maxSalaryComponents) {
			return fmt.Errorf("salary component list exceeded %d-row safety limit", maxSalaryComponents)
		}
		components = append(components, batch...)
		if len(batch) == 0 || int32(len(batch)) < componentPageSize || (total > 0 && int64(len(components)) >= total) {
			break
		}
	}

	inputs.taxBrackets, err = loadCompanyTaxBrackets(ctx, crudPort, tenantID, companyID)
	if err != nil {
		return payrollInputError{"Tax brackets", err}
	}

	leaveFrom, paidLeaveFrom, err := payrollLeaveLookback(ctx, crudPort, tenantID, companyID, runID, period)
	if err != nil {
		return payrollInputError{"Earlier payroll runs could not be loaded", err}
	}
	inputs.calendar, err = s.companyCalendar(ctx, tenantID, companyID, leaveFrom, period.end)
	if err != nil {
		return payrollInputError{"Company holidays could not be loaded", err}
	}
	leave, err := payrollApprovedLeave(ctx, crudPort, tenantID, companyID, leaveFrom, period.end, inputs.calendar)
	if err != nil {
		return payrollInputError{"Approved leave could not be loaded", err}
	}
	inputs.unpaidLeave = leave
	inputs.salaryAssignments, err = payrollSalaryAssignments(ctx, crudPort, tenantID, companyID)
	if err != nil {
		return payrollInputError{"Salary component assignments could not be loaded", err}
	}
	inputs.benefits, err = payrollBenefits(ctx, crudPort, tenantID, companyID, period)
	if err != nil {
		return payrollInputError{"Benefit enrollments could not be loaded", err}
	}

	inputs.settings, err = hrsettings.Load(ctx, crudPort, companyID)
	if err != nil {
		return payrollInputError{"Payroll settings could not be loaded", err}
	}
	if err := s.claimCommission(ctx, tenantID, companyID, employees, period, inputs.settings.CommissionPay); err != nil {
		return payrollInputError{"Approved commission could not be loaded", err}
	}
	inputs.payItems, err = duePayItems(ctx, crudPort, tenantID, companyID, period, leavingBy(employees, period.end))
	if err != nil {
		return payrollInputError{"Pay items could not be loaded", err}
	}
	inputs.paidElsewhere, err = salaryPaidElsewhere(ctx, crudPort, tenantID, companyID, runID, run.runType, period)
	if err != nil {
		return payrollInputError{"Other payroll runs of the period could not be loaded", err}
	}

	inputs.ytd, err = payrollYearToDate(ctx, crudPort, tenantID, companyID, runID, period, inputs.decimals)
	if err != nil {
		return payrollInputError{"Year-to-date pay could not be loaded", err}
	}
	hours := timesheetHours{}
	if !inputs.itemsOnly {
		hours, err = approvedTimesheetHours(ctx, crudPort, tenantID, companyID, period, employees, inputs.settings,
			s.overtimeCalendar(ctx, tenantID, companyID, inputs.calendar, leaveFrom))
		if err != nil {
			return payrollInputError{"Approved timesheet hours could not be loaded", err}
		}
		if inputs.unpaidLeave.attendanceCounts(inputs.settings, period.end) {
			missed, err := loadMissedTime(ctx, s.deps.DB, crudPort, tenantID, companyID, leaveFrom, period.end, inputs.settings)
			if err != nil {
				return payrollInputError{"Attendance could not be loaded", err}
			}
			inputs.unpaidLeave.addMissedTime(missed, inputs.settings, inputs.calendar)
		}
		inputs.daysOff, err = hourlyDaysOff(ctx, crudPort, tenantID, companyID, employees, leave.paid, paidLeaveFrom, period, inputs)
		if err != nil {
			return payrollInputError{"Paid days off could not be loaded", err}
		}
	}
	inputs.worked = hours.worked
	previews, skipped, err := buildPayrollPreviews(ctx, employees, components, inputs, period)
	if err != nil {
		return err
	}
	notes := skippedSummary(skipped)
	if len(previews) == 0 {
		// A run that pays nobody is an error to look at, not a payroll.
		if notes == "" {
			notes = "No employees to pay in this period."
			if inputs.itemsOnly {
				notes = "No approved pay items are due by the end of this period."
			}
		}
		return errors.New(notes)
	}
	if carried := carriedSummary(previews); carried != "" {
		notes = strings.TrimSpace(notes + "\n" + carried)
	}

	totals := sumPayrollPreviews(previews, inputs.decimals)

	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		txCrudPort := s.deps.CRUD
		// Only a run still in "processing" gets payslips: a run is
		// calculated once.
		pending, err := lockProcessingPayrollRun(txCtx, txCrudPort, runID)
		if err != nil || pending == nil {
			return err
		}

		// The run pays these hours: no later run pays them again.
		var paidEntries []payrollHoursEntry
		for _, p := range previews {
			paidEntries = append(paidEntries, hours.entries[p.EmployeeID]...)
		}
		if err := claimTimesheetEntries(txCtx, txCrudPort, runID, paidEntries); err != nil {
			return err
		}

		for _, p := range previews {
			payslipID := uuid.New().String()
			if _, err := createRecord(txCtx, txCrudPort, types.EntityPayslip, map[string]any{
				"id":                     payslipID,
				"company_id":             companyID,
				"tenant_id":              tenantID,
				"payroll_run_id":         runID,
				"employee_id":            p.EmployeeID,
				"employee_name":          p.EmployeeName,
				"period_start":           periodStart,
				"period_end":             periodEnd,
				"base_salary":            p.Base,
				"total_earnings":         p.Earnings,
				"total_deductions":       p.Deductions,
				"tax_amount":             p.Tax,
				"taxable_pay":            p.TaxablePay,
				"gross_pay":              p.Gross,
				"net_pay":                p.Net,
				"currency":               currency,
				"unpaid_leave_days":      p.UnpaidLeaveDays,
				"unpaid_leave_deduction": p.UnpaidLeaveDeduction,

				"benefit_deduction_pre_tax":     p.BenefitPreTax,
				"benefit_deduction_post_tax":    p.BenefitPostTax,
				"employer_benefit_contribution": p.EmployerBenefit,
				"employer_contributions":        p.EmployerContributions,
				"one_off_taxable":               p.OneOffTaxable,
				"cost_recovered":                p.CostRecovered,
				"advance_recovered":             p.AdvanceRecovered,
				"commission_pay":                p.CommissionPay,
				"is_hourly":                     p.Hourly,
				"hourly_rate":                   p.HourlyRate,
				"salary_paid_through":           p.SalaryPaidThrough,
				"status":                        "draft",
			}); err != nil {
				return fmt.Errorf("create payslip for %s: %w", p.EmployeeID, err)
			}
			if err := claimPayItems(txCtx, txCrudPort, tenantID, companyID, runID, payslipID, p.EmployeeID, p.PayItems); err != nil {
				return err
			}
			if err := recordLeaveDays(txCtx, txCrudPort, tenantID, companyID, runID, payslipID, p.LeaveDays, p.RefundedLeaveDays); err != nil {
				return err
			}
			if err := recordPaidDays(txCtx, txCrudPort, tenantID, companyID, runID, payslipID, p.PaidDays, p.TakenBackDays); err != nil {
				return err
			}
			for i, line := range p.Lines {
				if _, err := txCrudPort.Create(txCtx, "PayslipLine", map[string]any{
					"id":                  uuid.New().String(),
					"tenant_id":           tenantID,
					"company_id":          companyID,
					"payslip_id":          payslipID,
					"line_type":           line.Type,
					"salary_component_id": nullIfEmpty(line.ComponentID),
					"name":                line.Name,
					"amount":              line.Amount,
					"is_taxable":          line.Taxable,
					"sort_order":          i,
				}); err != nil {
					return fmt.Errorf("create payslip line for %s: %w", p.EmployeeID, err)
				}
			}
		}

		calculated, err := txCrudPort.Update(txCtx, "PayrollRun", runID, map[string]any{
			"status":                       runCalculated,
			"total_gross":                  totals.gross,
			"total_deductions":             totals.deductions,
			"total_tax":                    totals.tax,
			"total_net":                    totals.net,
			"total_employer_benefits":      totals.employerBenefits,
			"total_employer_contributions": totals.employerContributions,
			"employee_count":               len(previews),
			"notes":                        notes,
		})
		if err != nil {
			return fmt.Errorf("finalize payroll run: %w", err)
		}
		// The run waits for approval: workflows can ask for it (Request
		// approval) or tell the approvers.
		return publishMove(txCtx, s.deps.Outbox, events.PayrollRunCalculated, types.EntityPayrollRun, pending, calculated, nil)
	})
}

type payrollInputError struct {
	input string
	cause error
}

func (e payrollInputError) Error() string { return e.input + ": " + e.cause.Error() }
func (e payrollInputError) Unwrap() error { return e.cause }

func failureReason(err error) string {
	var input payrollInputError
	if errors.As(err, &input) {
		return input.input + ": " + failureReason(input.cause)
	}
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && strings.TrimSpace(appErr.Message) != "" {
		return appErr.Message
	}
	return err.Error()
}

// payrollCompanyContext is the context a run is calculated in: the whole
// company. A run pays every employee of the company, so the data scope of the
// user who started it (own records, a department) must not leave anyone out;
// the permission to run payroll was checked when it was started.
func payrollCompanyContext(ctx context.Context, tenantID, companyID string) context.Context {
	scope := tenant.FromContext(ctx).WithRole("tenant_admin")
	scope.TenantID, scope.CompanyID = tenantID, companyID
	return tenant.WithScope(ctx, scope)
}

// lockProcessingPayrollRun locks a run that still awaits its calculation, and
// returns nothing for any other.
func lockProcessingPayrollRun(ctx context.Context, crudPort plugincaps.CRUDPort, runID string) (map[string]any, error) {
	rows, _, err := crudPort.ListForUpdate(ctx, "PayrollRun", map[string]any{"id": runID}, 1, 0)
	if err != nil || len(rows) == 0 || mapString(rows[0], "id") != runID || !strings.EqualFold(mapString(rows[0], "status"), runProcessing) {
		return nil, err
	}
	return rows[0], nil
}

// failPayrollRun gives a committed run a bounded opportunity to leave "processing"
// even when the request that started it has timed out or disconnected.
func (s *Service) failPayrollRun(ctx context.Context, run payrollRunRef, failure error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	ctx = payrollCompanyContext(ctx, run.tenantID, run.companyID)
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		crudPort := s.deps.CRUD
		pending, err := lockProcessingPayrollRun(txCtx, crudPort, run.id)
		if err != nil || pending == nil {
			return err
		}
		// The calculation has failed, whatever a rule thinks of it.
		_, err = updateRecord(rulehooks.Settled(txCtx), crudPort, types.EntityPayrollRun, pending, map[string]any{
			"status": runError, "notes": failureReason(failure),
		})
		return err
	})
}
