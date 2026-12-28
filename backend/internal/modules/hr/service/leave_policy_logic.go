package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const hrLeavePolicyLogicKey = "hr.leave.policy"

// leavePolicyOutcome is what the leave policy decided about a request: whether
// its approved days deduct pay (stored on the request as
// raw_payload.deduct_pay; payroll reads it), or why it may not be booked.
type leavePolicyOutcome struct {
	deductPay bool
	// available is what the request may draw over the years it spans, when
	// capped (the type draws on a balance).
	available float64
	capped    bool
	// source is the rule that decided, empty when none could.
	source  logicinvoke.Source
	refusal error
}

// leaveFiling is how a request was sent: the company's day, which its notice
// counts from, and whether HR sent it for the employee.
type leaveFiling struct {
	day  time.Time
	byHR bool
}

// enforceLeavePolicy refuses a planned request the company's hr.leave.policy
// rule does not allow: the notice its type asks for, the balance it may draw
// on, a cap on consecutive days. The rule sees the facts (days requested,
// notice given, days available, who is booking) and answers; its decision is
// recorded on the collector of ctx (logicinvoke.WithDecisions). When the rule
// cannot run the built-in policy applies: notice unless HR books it, and no
// more than the balance. It runs in the caller's transaction: the balance
// rows it reads are locked as approval locks them.
func (s *DefaultService) enforceLeavePolicy(ctx context.Context, plan leavePlan) (leavePolicyOutcome, error) {
	byHR, err := s.bookedByHR(ctx, plan.employeeID)
	if err != nil {
		return leavePolicyOutcome{}, err
	}
	out, err := s.askLeavePolicy(ctx, plan, leaveFiling{day: s.companyToday(ctx), byHR: byHR})
	if err != nil {
		return out, err
	}
	if out.source != logicinvoke.SourceNone {
		return out, out.refusal
	}
	if err := s.refuseShortNotice(ctx, plan.leaveType, plan.employeeID, plan.start); err != nil {
		return out, err
	}
	return out, s.refuseOverBalance(ctx, plan.employeeID, crud.Stringify(plan.leaveType["id"]), plan.daysByYear, plan.end)
}

// leavePolicyAtApproval puts a pending request to the company's own rule
// again: its working days and the balance are what they are now, its notice and
// who filed it are what they were when it was sent. Without such a rule the
// outcome is empty: the built-in policy had its say when the request was sent,
// and approval draws no more than the balance.
func (s *DefaultService) leavePolicyAtApproval(ctx context.Context, rec leaveRecord, plan leavePlan) (leavePolicyOutcome, error) {
	own, err := runner.Own(ctx, hrLeavePolicyLogicKey)
	if err != nil || !own {
		return leavePolicyOutcome{}, err
	}
	employee, err := s.employeeInScope(ctx, rec.employeeID)
	if err != nil {
		return leavePolicyOutcome{}, err
	}
	user := strings.TrimSpace(conv.AsString(employee["user_id"]))
	out, err := s.askLeavePolicy(ctx, plan, leaveFiling{
		day:  companyday.Date(rec.createdAt, companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)),
		byHR: user == "" || user != rec.createdBy,
	})
	if err != nil || !out.source.Own() {
		return leavePolicyOutcome{}, err
	}
	return out, out.refusal
}

// askLeavePolicy asks the rule about a planned request. Approval draws each
// calendar year's days from that year's balance, so a year that has fewer than
// the request takes of it is a question of its own.
func (s *DefaultService) askLeavePolicy(ctx context.Context, plan leavePlan, filed leaveFiling) (leavePolicyOutcome, error) {
	byYear, err := s.leaveAvailability(ctx, plan)
	if err != nil {
		return leavePolicyOutcome{}, err
	}
	var available float64
	for _, days := range byYear {
		available += days
	}
	out := s.askLeaveRule(ctx, plan, filed, leaveDays{need: plan.days, available: money.Round(available, leaveDayDecimals), capped: len(byYear) > 0})
	if out.source == logicinvoke.SourceNone || len(plan.daysByYear) == 1 {
		return out, nil
	}
	for _, year := range sortedYears(plan.daysByYear) {
		if out.refusal != nil {
			break
		}
		need := plan.daysByYear[year]
		left, capped := byYear[year]
		if !capped || need <= left {
			continue
		}
		var part leavePolicyOutcome
		if out.source.Own() {
			part = s.askLeaveRule(ctx, plan, filed, leaveDays{need: need, available: left, capped: true, year: year})
		}
		if part.source == logicinvoke.SourceNone {
			part.refusal = insufficientLeave(plan.leaveType, need, year, left)
		}
		out.refusal, out.deductPay = part.refusal, out.deductPay || part.deductPay
	}
	//nolint:nilerr // intentional fallback/not-found return
	return out, nil
}

// leaveDays are the days the rule is asked about: a whole request's, or the
// ones it takes of one calendar year.
type leaveDays struct {
	need, available float64
	capped          bool
	year            int
}

func (s *DefaultService) askLeaveRule(ctx context.Context, plan leavePlan, filed leaveFiling, days leaveDays) leavePolicyOutcome {
	lt := plan.leaveType
	isPaid := true
	if paid, ok := lt["is_paid"].(bool); ok && !paid {
		isPaid = false
	}
	out := leavePolicyOutcome{deductPay: !isPaid, available: days.available, capped: days.capped}
	minNotice := int(conv.ToFloat64(lt["min_notice_days"]))
	r, ok := logicinvoke.ResolveOptional(ctx, hrLeavePolicyLogicKey, map[string]any{
		"employee_id":       plan.employeeID,
		"leave_type_id":     crud.Stringify(lt["id"]),
		"leave_type":        conv.AsString(lt["name"]),
		"is_paid":           isPaid,
		"requested_days":    days.need,
		"notice_days":       int(plan.start.Sub(leaveDate(filed.day)).Hours() / 24),
		"min_notice_days":   max(minNotice, 0),
		"balance_available": days.available,
		"balance_capped":    days.capped,
		"requested_by_hr":   filed.byHR,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return out
	}
	out.source = r.Source
	if allowed, _ := r.Output["allowed"].(bool); !allowed {
		out.refusal = logicinvoke.Refused(ctx, hrLeavePolicyLogicKey, leavePolicyRefusal(strings.TrimSpace(crud.Stringify(r.Output["reason"])), lt, days, minNotice))
		return out
	}
	if maxDays, found := logicinvoke.FloatOutput(r.Output, "max_days"); found && maxDays > 0 && days.need > maxDays {
		out.refusal = logicinvoke.Refused(ctx, hrLeavePolicyLogicKey, leavePolicyRefusal("over_max_days", lt, days, int(maxDays)))
		return out
	}
	if deduct, ok := r.Output["deduct_pay"].(bool); ok {
		out.deductPay = deduct
	}
	return out
}

// leaveAvailability is how many days the employee can still draw for the
// request in each calendar year it spans. A year that is not capped (unpaid
// leave without a balance row) has no entry.
func (s *DefaultService) leaveAvailability(ctx context.Context, plan leavePlan) (map[int]float64, error) {
	leaveTypeID := crud.Stringify(plan.leaveType["id"])
	byYear := map[int]float64{}
	for _, year := range sortedYears(plan.daysByYear) {
		row, err := s.leaveBalanceRow(ctx, plan.employeeID, leaveTypeID, year)
		if err != nil {
			return nil, err
		}
		available, capped, err := s.leaveAvailable(ctx, plan.employeeID, plan.leaveType, row, year, lastDayIn(year, plan.end))
		if err != nil {
			return nil, err
		}
		if capped {
			byYear[year] = available
		}
	}
	return byYear, nil
}

// leavePolicyRefusal is the refusal for a reason the rule answered; its own
// codes read like the built-in refusals, anything else is quoted.
func leavePolicyRefusal(reason string, lt map[string]any, days leaveDays, limit int) error {
	name := conv.AsString(lt["name"])
	switch reason {
	case "short_notice":
		return apperr.Validation(fmt.Sprintf("%s needs %d days' notice.", name, limit))
	case "over_balance":
		if days.year > 0 {
			return insufficientLeave(lt, days.need, days.year, days.available)
		}
		return apperr.Validation(fmt.Sprintf("insufficient leave balance: %g working day(s) requested, %g %s day(s) available", days.need, days.available, name))
	case "over_max_days":
		return apperr.Validation(fmt.Sprintf("%s requests may cover at most %d working days; split this one.", name, limit))
	case "":
		return apperr.Validation("The company's leave policy does not allow this request.")
	default:
		return apperr.Validation(fmt.Sprintf("The company's leave policy does not allow this request (%s).", strings.ReplaceAll(reason, "_", " ")))
	}
}
