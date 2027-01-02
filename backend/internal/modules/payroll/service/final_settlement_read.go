package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (p *payrollRunPort) leaving(ctx context.Context) (plugincaps.HRLeavingPort, error) {
	return pluginkit.NewPort(p.registry, pluginkit.HRLeavingCapability).Resolve(ctx)
}

// settlementWork is a settlement worked out from the records as they are now.
type settlementWork struct {
	employeeID, leavingAs, currency string
	start, lastDay                  time.Time
	years                           float64
	pay                             leavingPay
	lines                           []types.SettlementLine
	decimals                        int
}

// settlementBlock is why a settlement cannot be worked out yet: something the
// company fills in first.
func settlementBlock(emp map[string]any) string {
	start, hired := mapDate(emp, "hire_date")
	lastDay, leaves := mapDate(emp, "termination_date")
	switch {
	case !leaves:
		return "Set the last working day on the employee first: a settlement is worked out to it."
	case !hired:
		return "Set the hire date on the employee first: years of service are counted from it."
	case lastDay.Before(start):
		return "The last working day is before the hire date; correct them first."
	}
	return ""
}

func leavingAs(emp map[string]any) string {
	for _, key := range []string{"leaving_status", "employment_status"} {
		if strings.EqualFold(mapString(emp, key), "resigned") {
			return "resigned"
		}
		if mapString(emp, key) != "" {
			break
		}
	}
	return "terminated"
}

func (p *payrollRunPort) settlementEmployee(ctx context.Context, scope tenant.Scope, id string) (map[string]any, error) {
	authz := p.authz
	if authz == nil {
		authz = pluginkit.AuthorizationFromRegistry(p.registry)
	}
	if err := authz.CheckPermission(ctx, "employeecompensation", plugincaps.ActionView); err != nil {
		return nil, err
	}
	if id = strings.TrimSpace(id); id == "" {
		return nil, apperr.Validation("say which employee")
	}
	emp, err := p.crud.Get(ctx, "Employee", id)
	if err != nil {
		return nil, err
	}
	if emp == nil || conv.AsString(emp["company_id"]) != scope.CompanyID {
		return nil, apperr.NotFound("Employee", id)
	}
	if !authz.PassesDataScope(ctx, "employee", emp) {
		return nil, apperr.Forbidden("this employee is outside your scope")
	}
	return emp, nil
}

func (p *payrollRunPort) workOutSettlement(ctx context.Context, scope tenant.Scope, employeeID string) (settlementWork, error) {
	var work settlementWork
	emp, err := p.settlementEmployee(ctx, scope, employeeID)
	if err != nil {
		return work, err
	}
	if why := settlementBlock(emp); why != "" {
		return work, apperr.Validation(why)
	}
	work.employeeID, work.leavingAs = conv.AsString(emp["id"]), leavingAs(emp)
	work.start, _ = mapDate(emp, "hire_date")
	work.lastDay, _ = mapDate(emp, "termination_date")
	if work.currency, err = plugincaps.CompanyCurrency(ctx, p.crud, scope.CompanyID); err != nil {
		return work, err
	}
	work.decimals = money.Decimals(work.currency)
	settings, err := hrsettings.Load(ctx, p.crud, scope.CompanyID)
	if err != nil {
		return work, err
	}
	leaving, err := p.leaving(ctx)
	if err != nil {
		return work, err
	}
	leave, err := leaving.LeaveToPayOut(ctx, work.employeeID, work.lastDay)
	if err != nil {
		return work, err
	}
	segments, err := loadPaySegments(ctx, p.pool, scope.TenantID, scope.CompanyID, work.employeeID)
	if err != nil {
		return work, err
	}
	emp = withPaySegments([]map[string]any{emp}, segments, payrollPeriod{start: work.lastDay, end: work.lastDay})[0]
	if needsDayPay(settings, leave, isHourly(emp)) {
		return work, apperr.Validation("Say what a month's pay is divided by to get the pay of a day first: HR settings, When somebody leaves.")
	}
	components, err := allRows(ctx, p.crud.List, "SalaryComponent", map[string]any{"company_id": scope.CompanyID, "is_active": true, "__full_row": true})
	if err != nil {
		return work, err
	}
	assignments, err := payrollSalaryAssignments(ctx, p.crud, scope.TenantID, scope.CompanyID)
	if err != nil {
		return work, err
	}
	if work.pay, err = leavingPayOf(emp, components, assignments, work.lastDay, settings, work.decimals); err != nil {
		return work, err
	}
	if (len(leave) > 0 || len(settings.ServiceTiers) > 0) && work.pay.month <= 0 {
		return work, apperr.Validation("Set the employee's pay first: the settlement is worked out from it.")
	}
	work.years = serviceYears(work.start, work.lastDay, settings.ServiceWholeYears)
	work.lines = calculatedLines(settings, leave, work.years, work.pay, work.leavingAs == "resigned", work.decimals)
	return work, nil
}

// sameAs reports whether a saved settlement still says what is worked out now.
func (w settlementWork) sameAs(row map[string]any, saved []types.SettlementLine) bool {
	start, _ := mapDate(row, "service_start")
	lastDay, _ := mapDate(row, "last_day")
	if !start.Equal(w.start) || !lastDay.Equal(w.lastDay) || conv.FirstString(row, "leaving_as") != w.leavingAs {
		return false
	}
	var calculated []types.SettlementLine
	for _, l := range saved {
		if l.Type == types.SettlementLeave || l.Type == types.SettlementEndOfService {
			calculated = append(calculated, l)
		}
	}
	return slices.EqualFunc(calculated, w.lines, func(a, b types.SettlementLine) bool {
		return a.Type == b.Type && a.LeaveTypeID == b.LeaveTypeID && a.LeaveYear == b.LeaveYear && a.Taxable == b.Taxable &&
			money.ToMinor(a.Amount, w.decimals) == money.ToMinor(b.Amount, w.decimals) && math.Abs(a.Days-b.Days) < 0.005
	})
}

// liveSettlement locks the settlement of the employment that began on start:
// one that was not cancelled and ends on or after that day.
func (p *payrollRunPort) liveSettlement(ctx context.Context, scope tenant.Scope, employeeID string, start time.Time) (map[string]any, error) {
	rows, _, err := p.crud.ListForUpdate(ctx, types.EntityFinalSettlement, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
		"status": map[string]any{"$ne": types.SettlementCancelled}, "__skip_total": true,
	}, 50, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if lastDay, ok := mapDate(row, "last_day"); ok && !lastDay.Before(start) {
			return row, nil
		}
	}
	return nil, nil
}

// GetSettlement reads a settlement by its id, or the live one of an employee.
func (p *payrollRunPort) GetSettlement(ctx context.Context, req types.SettlementRequest) (types.SettlementAnswer, error) {
	scope, err := settlementScope(ctx)
	if err != nil {
		return types.SettlementAnswer{}, err
	}
	if id := strings.TrimSpace(req.ID); id != "" {
		found, err := p.readSettlement(ctx, scope, map[string]any{"id": id})
		if err == nil && found == nil {
			err = apperr.NotFound(types.EntityFinalSettlement, id)
		}
		return types.SettlementAnswer{Settlement: found}, err
	}
	emp, err := p.settlementEmployee(ctx, scope, req.EmployeeID)
	if err != nil {
		return types.SettlementAnswer{}, err
	}
	filter := map[string]any{"employee_id": emp["id"], "status": map[string]any{"$ne": types.SettlementCancelled}}
	if start, ok := mapDate(emp, "hire_date"); ok {
		filter["last_day"] = map[string]any{"$gte": start.Format(time.DateOnly)}
	}
	found, err := p.readSettlement(ctx, scope, filter)
	if err != nil {
		return types.SettlementAnswer{}, err
	}
	return types.SettlementAnswer{Settlement: found, Blocked: settlementBlock(emp)}, nil
}

func (p *payrollRunPort) readSettlement(ctx context.Context, scope tenant.Scope, filter map[string]any) (*types.Settlement, error) {
	filter["tenant_id"], filter["company_id"], filter["__skip_total"] = scope.TenantID, scope.CompanyID, true
	rows, _, err := p.crud.List(ctx, types.EntityFinalSettlement, filter, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	emp, err := p.settlementEmployee(ctx, scope, conv.FirstString(row, "employee_id"))
	if err != nil {
		return nil, err
	}
	out := &types.Settlement{
		ID: conv.FirstString(row, "id"), EmployeeID: conv.FirstString(row, "employee_id"),
		EmployeeName: payrollEmployeeName(emp), EmployeeNumber: mapString(emp, "employee_number"), JobTitle: mapString(emp, "job_title"),
		ServiceStart: payrollDate(row, "service_start"), LastDay: payrollDate(row, "last_day"), LeavingAs: conv.FirstString(row, "leaving_as"),
		Status: conv.FirstString(row, "status"), ServiceYears: conv.ToFloat64(row["service_years"]),
		MonthPay: conv.ToFloat64(row["month_pay"]), DayPay: conv.ToFloat64(row["day_pay"]), Currency: conv.FirstString(row, "currency"),
		TotalPay: conv.ToFloat64(row["total_pay"]), TotalDeductions: conv.ToFloat64(row["total_deductions"]), Notes: mapString(row, "notes"),
		PreparedBy: conv.FirstString(row, "prepared_by"), PreparedAt: timeText(row["prepared_at"]),
		ApprovedBy: mapString(row, "approved_by"), ApprovedAt: timeText(row["approved_at"]),
		CancelledAt: timeText(row["cancelled_at"]), CancelReason: mapString(row, "cancel_reason"), Runs: []types.SettlementRun{},
	}
	if out.Lines, err = p.settlementLines(ctx, scope, out.ID); err != nil {
		return nil, err
	}
	if out.Status != types.SettlementCancelled {
		out.Changed = payrollDate(emp, "hire_date") != out.ServiceStart || payrollDate(emp, "termination_date") != out.LastDay || leavingAs(emp) != out.LeavingAs
	}
	if err := p.settlementPaidBy(ctx, scope, out); err != nil {
		return nil, err
	}
	loans, err := allRows(ctx, p.crud.List, types.EntityEmployeeLoan, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": out.EmployeeID, "status": types.LoanActive,
	})
	if err != nil {
		return nil, err
	}
	for _, loan := range loans {
		out.LoansOwed += conv.ToFloat64(loan["outstanding"])
	}
	out.LoansOwed = money.Round(out.LoansOwed, money.Decimals(out.Currency))
	out.CommissionOwed, out.CommissionWithPayroll, err = p.commissionOwed(ctx, scope, out.EmployeeID)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *payrollRunPort) settlementLines(ctx context.Context, scope tenant.Scope, id string) ([]types.SettlementLine, error) {
	rows, err := allRows(ctx, p.crud.List, types.EntityFinalSettlementLine, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "settlement_id": id,
	})
	if err != nil {
		return nil, fmt.Errorf("list settlement lines: %w", err)
	}
	slices.SortFunc(rows, func(a, b map[string]any) int {
		return int(conv.ToFloat64(a["sort_order"])) - int(conv.ToFloat64(b["sort_order"]))
	})
	out := make([]types.SettlementLine, 0, len(rows))
	for _, row := range rows {
		lineType := conv.FirstString(row, "line_type")
		out = append(out, types.SettlementLine{
			Type: lineType, Name: conv.FirstString(row, "name"), Detail: mapString(row, "detail"), Amount: conv.ToFloat64(row["amount"]),
			Taxable: mapBool(row, "is_taxable"), Deduction: isSettlementDeduction(lineType),
			LeaveTypeID: mapString(row, "leave_type_id"), LeaveYear: int(conv.ToFloat64(row["leave_year"])), Days: conv.ToFloat64(row["days"]),
		})
	}
	return out, nil
}

// settlementPaidBy finds the payroll runs that took the settlement's lines.
func (p *payrollRunPort) settlementPaidBy(ctx context.Context, scope tenant.Scope, out *types.Settlement) error {
	items, err := allRows(ctx, p.crud.List, types.EntityPayrollPayItem, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "source_type": types.PayItemSourceSettlement, "source_id": out.ID,
		"__fields": []string{"id", "status", "paid_in_run_id", "payslip_id"},
	})
	if err != nil {
		return err
	}
	firstSlip := make(map[string]string)
	var ids []string
	for _, item := range items {
		runID := mapString(item, "paid_in_run_id")
		if conv.FirstString(item, "status") == types.PayItemApproved {
			out.Waiting++
			continue
		}
		if runID == "" {
			continue
		}
		runID, err := entityid.ValidateParam("id", runID)
		if err != nil {
			return err
		}
		if _, seen := firstSlip[runID]; !seen {
			firstSlip[runID] = mapString(item, "payslip_id")
			ids = append(ids, runID)
		}
	}
	for batch := range slices.Chunk(ids, pagination.InternalScanBatch) {
		rows, err := p.crud.ListData(ctx, types.EntityPayrollRun, map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "id": map[string]any{"$in": batch},
			"__fields": []string{"id", "run_number", "status"},
		}, int32(len(batch)), 0)
		if err != nil {
			return err
		}
		byID := make(map[string]map[string]any, len(rows))
		for _, row := range rows {
			byID[mapString(row, "id")] = row
		}
		for _, id := range batch {
			run, found := byID[id]
			if !found {
				return apperr.NotFound(types.EntityPayrollRun, id)
			}
			out.Runs = append(out.Runs, types.SettlementRun{
				ID: id, RunNumber: mapString(run, "run_number"), Status: mapString(run, "status"), PayslipID: firstSlip[id],
			})
		}
	}
	return nil
}

func timeText(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	case string:
		return t
	}
	return ""
}
