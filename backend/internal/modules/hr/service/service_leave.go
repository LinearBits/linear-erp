package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) CreateLeaveRequest(
	ctx context.Context,
	req types.CreateLeaveRequest,
) (*types.LeaveRequestResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CreateLeaveRequest")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "CreateLeaveRequest")

	plan, err := s.planLeaveRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	req.EmployeeID = plan.employeeID
	start, end, days := plan.start, plan.end, plan.days

	var row map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Serialize an employee's requests so the overlap check below reports
		// a clash readably; leave_requests_employee_no_overlap is the backstop.
		if err := lockEmployeeWrites(txCtx, leaveRequestLockKey(req.EmployeeID), req.EmployeeID); err != nil {
			return err
		}
		if err := s.checkLeaveEmployment(txCtx, req.EmployeeID, start, end, false); err != nil {
			return err
		}
		if err := s.rejectOverlappingLeave(txCtx, req.EmployeeID, start, end); err != nil {
			return err
		}
		// The company's leave policy rule decides whether the request may be
		// sent and whether its days deduct pay; the request records both.
		txCtx, decisions := logicinvoke.WithDecisions(txCtx)
		policy, err := s.enforceLeavePolicy(txCtx, plan)
		if err != nil {
			return err
		}
		payload := map[string]any{"deduct_pay": policy.deductPay}
		if raw, ok := logicinvoke.PayloadWithDecisions(payload, decisions.List()); ok {
			payload = raw
		}
		row, err = s.leaveRequests.Create(txCtx, map[string]any{
			"employee_id":   req.EmployeeID,
			"leave_type_id": req.LeaveTypeID,
			"start_date":    start.Format(dateLayout),
			"end_date":      end.Format(dateLayout),
			"days":          days,
			"status":        "pending",
			"reason":        req.Reason,
			"raw_payload":   payload,
		})
		if err != nil {
			return err
		}
		row, err = s.routeLeaveApproval(txCtx, row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return leaveResponse(row)
}

const dateLayout = "2006-01-02"

// leavePlan is what a leave request books: whose, of which type, which
// days, and how many working days fall in each calendar year.
type leavePlan struct {
	employeeID string
	leaveType  map[string]any
	start, end time.Time
	days       float64
	daysByYear map[int]float64
}

// planLeaveRequest validates a leave request the way createLeaveRequest
// does before it books anything: whose leave, the leave type, the dates and
// the working days in the company calendar. The leave policy (notice,
// balance) is enforced in the transaction, by enforceLeavePolicy.
func (s *DefaultService) planLeaveRequest(ctx context.Context, req types.CreateLeaveRequest) (leavePlan, error) {
	employeeID, err := s.leaveSubject(ctx, req.EmployeeID)
	if err != nil {
		return leavePlan{}, err
	}
	if strings.TrimSpace(req.LeaveTypeID) == "" {
		return leavePlan{}, apperr.Validation("Choose a leave type.")
	}
	leaveType, err := s.activeLeaveType(ctx, req.LeaveTypeID)
	if err != nil {
		return leavePlan{}, err
	}
	if req.StartDate.IsZero() || req.EndDate.IsZero() {
		return leavePlan{}, apperr.Validation("Enter the start and end dates.")
	}
	start, end := leaveDate(req.StartDate), leaveDate(req.EndDate)
	if end.Before(start) {
		return leavePlan{}, apperr.Validation("The end date must not be before the start date.")
	}
	if err := s.checkLeaveEmployment(ctx, employeeID, start, end, false); err != nil {
		return leavePlan{}, err
	}
	cal, err := s.callerCompanyCalendar(ctx, start, end)
	if err != nil {
		return leavePlan{}, err
	}
	days, daysByYear := leaveDaysByYear(start, end, cal)
	if days <= 0 {
		return leavePlan{}, apperr.Validation("The dates you picked are all weekends or public holidays.")
	}
	return leavePlan{employeeID: employeeID, leaveType: leaveType, start: start, end: end, days: days, daysByYear: daysByYear}, nil
}

// PreviewLeaveRequest is what CreateLeaveRequest would book for the same
// request, without booking it: the working days, per calendar year. It
// refuses what CreateLeaveRequest refuses (overlap, the leave policy), so the
// form can show the count, or the reason, before the request is sent.
func (s *DefaultService) PreviewLeaveRequest(
	ctx context.Context,
	req types.CreateLeaveRequest,
) (*types.LeavePreviewResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PreviewLeaveRequest")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "PreviewLeaveRequest")

	plan, err := s.planLeaveRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	// The balance read locks its row (it is shared with approval), so it runs
	// in a transaction of its own; nothing is written.
	var policy leavePolicyOutcome
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.rejectOverlappingLeave(txCtx, plan.employeeID, plan.start, plan.end); err != nil {
			return err
		}
		var err error
		policy, err = s.enforceLeavePolicy(txCtx, plan)
		return err
	})
	if err != nil {
		return nil, err
	}
	byYear := make(map[string]float64, len(plan.daysByYear))
	for year, days := range plan.daysByYear {
		byYear[strconv.Itoa(year)] = days
	}
	out := &types.LeavePreviewResponse{
		Days:        plan.days,
		WorkingDays: plan.days,
		DaysByYear:  byYear,
		StartDate:   plan.start.Format(dateLayout),
		EndDate:     plan.end.Format(dateLayout),
		PaidDays:    plan.days,
	}
	if policy.deductPay {
		out.PaidDays, out.UnpaidDays = 0, plan.days
	}
	if policy.capped {
		before := policy.available
		after := money.Round(before-plan.days, leaveDayDecimals)
		out.BalanceBefore, out.BalanceAfter = &before, &after
	}
	return out, nil
}

// refuseShortNotice is the built-in notice policy, applied when the leave
// policy rule cannot run: leave of a type that needs notice (its
// min_notice_days) may not start sooner than that after the company's
// today. HR (employee:edit) may book it at once, e.g. for sick leave
// reported late.
func (s *DefaultService) refuseShortNotice(ctx context.Context, leaveType map[string]any, employeeID string, start time.Time) error {
	notice := int(conv.ToFloat64(leaveType["min_notice_days"]))
	if notice <= 0 {
		return nil
	}
	if byHR, err := s.bookedByHR(ctx, employeeID); err != nil || byHR {
		return err
	}
	earliest := s.companyToday(ctx).AddDate(0, 0, notice)
	if start.Before(earliest) {
		return apperr.Validation(fmt.Sprintf("%s needs %d days' notice: start it on %s or later.",
			conv.AsString(leaveType["name"]), notice, earliest.Format(dateLayout)))
	}
	return nil
}

// leaveSubject is whose leave a request is: the caller's own employee, or,
// for HR (employee:edit), the employee named in the request.
func (s *DefaultService) leaveSubject(ctx context.Context, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	own, ownErr := s.ownEmployeeID(ctx)
	if requested == "" || requested == own {
		return own, ownErr
	}
	if !s.isHR(ctx) {
		return "", apperr.Forbidden("you can request and withdraw only your own leave")
	}
	return requested, nil
}

func (s *DefaultService) checkLeaveEmployment(ctx context.Context, employeeID string, start, end time.Time, allowHistorical bool) error {
	emp, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return err
	}
	left, hasLeft := mapDate(emp, "termination_date")
	if (endsEmployment(emp["employment_status"]) || conv.ToBool(emp["archived"])) && (!allowHistorical || !hasLeft) {
		name := strings.TrimSpace(conv.AsString(emp["full_name"]))
		if name == "" {
			name = "This employee"
		}
		return apperr.Validation(name + " no longer works here; leave cannot be booked for a former employee").
			WithDetails(map[string]any{"field": "employee_id", "reason": "former_employee"})
	}
	if hired, ok := mapDate(emp, "hire_date"); ok && start.Before(hired) {
		return apperr.Validation("Leave cannot start before the employee's hire date.")
	}
	if hasLeft && end.After(left) {
		return apperr.Validation("Leave cannot extend beyond the employee's termination date.")
	}
	return nil
}

// bookedByHR reports whether HR is booking someone else's leave: only then
// may the notice a leave type asks for be skipped (sick leave reported late).
// HR's own leave follows the same notice as everyone's.
func (s *DefaultService) bookedByHR(ctx context.Context, employeeID string) (bool, error) {
	if !s.isHR(ctx) {
		return false, nil
	}
	own, err := s.ownEmployeeID(ctx)
	if err != nil && !apperr.IsClientStatus(err) {
		return false, err
	}
	return strings.TrimSpace(employeeID) == "" || strings.TrimSpace(employeeID) != own, nil
}

// isHR reports whether the caller administers employee records
// (employee:edit): HR may act on anyone's leave.
func (s *DefaultService) isHR(ctx context.Context) bool {
	return s.authorizationPort().CheckPermission(ctx, "employee", plugincaps.ActionEdit) == nil
}

// leaveResponse maps a stored leave request row.
func leaveResponse(row map[string]any) (*types.LeaveRequestResponse, error) {
	rec, err := conv.ToStructResult[types.LeaveRequest](row)
	if err != nil {
		return nil, err
	}
	out := types.MapLeaveRequest(&rec)
	out.Days = conv.ToFloat64(row["days"])
	return out, nil
}

// companyToday is today's calendar date in the company's timezone (UTC when
// it has none): a leave day starts at the company's midnight, not the server's.
func (s *DefaultService) companyToday(ctx context.Context) time.Time {
	return companyday.Today(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID, s.deps.Now(ctx))
}

// leaveDate drops clock time and zone so day arithmetic is immune to DST.
func leaveDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// leaveDaysByYear counts the working days of a request (inclusive; weekend
// days and company holidays excluded), split by calendar year.
func leaveDaysByYear(start, end time.Time, cal workCalendar) (float64, map[int]float64) {
	from, to := leaveDate(start), leaveDate(end)
	byYear := map[int]float64{}
	if to.Before(from) {
		to = from
	}
	var total float64
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if !cal.isWorkingDay(d) {
			continue
		}
		byYear[d.Year()]++
		total++
	}
	return total, byYear
}

// defaultWeekend applies when the company has no weekend_days setting.
var defaultWeekend = map[time.Weekday]bool{time.Friday: true, time.Saturday: true}

// callerCompanyCalendar is the caller's company calendar over [start, end].
func (s *DefaultService) callerCompanyCalendar(ctx context.Context, start, end time.Time) (workCalendar, error) {
	scope := tenant.FromContext(ctx)
	return s.companyCalendar(ctx, scope.TenantID, scope.CompanyID, start, end)
}

// companyWeekendFor reads companies.settings.weekend_days (weekday names or
// 0=Sunday…6=Saturday); unset means Friday and Saturday.
func (s *DefaultService) companyWeekendFor(ctx context.Context, companyID string) (map[time.Weekday]bool, error) {
	settings, err := s.companySettings(ctx, companyID)
	if err != nil {
		return nil, err
	}
	if settings["weekend_days"] == nil {
		return defaultWeekend, nil
	}
	weekend, ok := parseWeekendDays(settings)
	if !ok {
		return nil, apperr.Validation("the company's weekend_days setting is invalid; fix it in the work week settings")
	}
	return weekend, nil
}

func parseWeekendDays(settings any) (map[time.Weekday]bool, bool) {
	parsed, err := settingsMap(settings)
	if err != nil || parsed == nil {
		return nil, false
	}
	raw, ok := parsed["weekend_days"].([]any)
	if !ok {
		return nil, false
	}
	names := map[string]time.Weekday{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		names[strings.ToLower(d.String())] = d
		names[strings.ToLower(d.String()[:3])] = d
	}
	out := map[time.Weekday]bool{}
	for _, item := range raw {
		switch v := item.(type) {
		case string:
			d, ok := names[strings.ToLower(strings.TrimSpace(v))]
			if !ok {
				return nil, false
			}
			out[d] = true
		case float64:
			if v < 0 || v > 6 || v != float64(int(v)) {
				return nil, false
			}
			out[time.Weekday(int(v))] = true
		default:
			return nil, false
		}
	}
	// An empty list is a seven-day working week; a week with no working day
	// is not a usable setting.
	if len(out) == 7 {
		return nil, false
	}
	return out, true
}

func sortedYears(byYear map[int]float64) []int {
	years := make([]int, 0, len(byYear))
	for y := range byYear {
		years = append(years, y)
	}
	sort.Ints(years)
	return years
}

// rejectOverlappingLeave fails when the employee already has pending or
// approved leave covering any day of [start, end].
func (s *DefaultService) rejectOverlappingLeave(ctx context.Context, employeeID string, start, end time.Time) error {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"employee_id":  employeeID,
		"__skip_total": true,
	}
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.leaveRequests.List(ctx, filters, pageSize, offset)
		if err != nil {
			return err
		}
		for _, r := range rows {
			status := strings.ToLower(strings.TrimSpace(conv.AsString(r["status"])))
			if conv.AsString(r["employee_id"]) != employeeID || (status != "pending" && status != "approved") {
				continue
			}
			from, okFrom := mapDate(r, "start_date")
			to, okTo := mapDate(r, "end_date")
			if !okFrom || !okTo || to.Before(start) || from.After(end) {
				continue
			}
			return apperr.Conflict("The employee already has " + status + " leave on some of these dates.")
		}
		if len(rows) < int(pageSize) {
			return nil
		}
	}
}

// leaveType loads a leave type of the caller's company.
func (s *DefaultService) leaveType(ctx context.Context, leaveTypeID string) (map[string]any, error) {
	row, err := s.deps.CRUD.Get(ctx, "LeaveType", leaveTypeID)
	if err != nil {
		return nil, err
	}
	if row == nil || conv.AsString(row["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return nil, apperr.NotFound("LeaveType", leaveTypeID)
	}
	return row, nil
}

// activeLeaveType is leaveType for a new request: HR retires a leave type by
// deactivating it, after which it can no longer be requested.
func (s *DefaultService) activeLeaveType(ctx context.Context, leaveTypeID string) (map[string]any, error) {
	row, err := s.leaveType(ctx, leaveTypeID)
	if err != nil {
		return nil, err
	}
	if active, ok := row["is_active"].(bool); ok && !active {
		return nil, apperr.Validation("leave type " + conv.AsString(row["name"]) + " is no longer active")
	}
	return row, nil
}
