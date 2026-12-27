package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const hrLeavePolicyLogicKey = "hr.leave.policy"

// leavePolicyOutcome is what the company's leave policy decided about a
// request it allows: whether its approved days deduct pay (stored on the
// request as raw_payload.deduct_pay; payroll reads it).
type leavePolicyOutcome struct {
	deductPay bool
	// available is what the request may draw over the years it spans, when
	// capped (the type draws on a balance).
	available float64
	capped    bool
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
	lt := plan.leaveType
	isPaid := true
	if paid, ok := lt["is_paid"].(bool); ok && !paid {
		isPaid = false
	}
	out := leavePolicyOutcome{deductPay: !isPaid}
	available, capped, err := s.leaveAvailability(ctx, plan)
	if err != nil {
		return out, err
	}
	out.available, out.capped = available, capped
	minNotice := int(conv.ToFloat64(lt["min_notice_days"]))
	today := leaveDate(s.companyToday(ctx))
	noticeDays := int(plan.start.Sub(today).Hours() / 24)
	byHR, err := s.bookedByHR(ctx, plan.employeeID)
	if err != nil {
		return out, err
	}
	r, ok := logicinvoke.ResolveOptional(ctx, hrLeavePolicyLogicKey, map[string]any{
		"employee_id":       plan.employeeID,
		"leave_type_id":     crud.Stringify(lt["id"]),
		"leave_type":        conv.AsString(lt["name"]),
		"is_paid":           isPaid,
		"requested_days":    plan.days,
		"notice_days":       noticeDays,
		"min_notice_days":   max(minNotice, 0),
		"balance_available": available,
		"balance_capped":    capped,
		"requested_by_hr":   byHR,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		if err := s.refuseShortNotice(ctx, lt, plan.employeeID, plan.start); err != nil {
			return out, err
		}
		return out, s.refuseOverBalance(ctx, plan.employeeID, crud.Stringify(lt["id"]), plan.daysByYear, plan.end)
	}
	if allowed, _ := r.Output["allowed"].(bool); !allowed {
		return out, apperr.Validation(leavePolicyRefusal(strings.TrimSpace(crud.Stringify(r.Output["reason"])), lt, plan, minNotice, available))
	}
	if maxDays, found := logicinvoke.FloatOutput(r.Output, "max_days"); found && maxDays > 0 && plan.days > maxDays {
		return out, apperr.Validation(leavePolicyRefusal("over_max_days", lt, plan, int(maxDays), available))
	}
	// The rule sees one number for all the years; approval draws from each.
	if capped && len(plan.daysByYear) > 1 {
		if err := s.refuseOverBalance(ctx, plan.employeeID, crud.Stringify(lt["id"]), plan.daysByYear, plan.end); err != nil {
			return out, err
		}
	}
	if deduct, ok := r.Output["deduct_pay"].(bool); ok {
		out.deductPay = deduct
	}
	return out, nil
}

// leaveAvailability is how many days the employee can still draw for the
// request, over the calendar years it spans, and whether the type draws on
// a balance at all (unpaid leave without a balance row is not capped).
func (s *DefaultService) leaveAvailability(ctx context.Context, plan leavePlan) (available float64, capped bool, err error) {
	leaveTypeID := crud.Stringify(plan.leaveType["id"])
	for _, year := range sortedYears(plan.daysByYear) {
		row, err := s.leaveBalanceRow(ctx, plan.employeeID, leaveTypeID, year)
		if err != nil {
			return 0, false, err
		}
		a, c, err := s.leaveAvailable(ctx, plan.employeeID, plan.leaveType, row, year, lastDayIn(year, plan.end))
		if err != nil {
			return 0, false, err
		}
		if c {
			capped = true
			available += a
		}
	}
	return money.Round(available, leaveDayDecimals), capped, nil
}

// leavePolicyRefusal is the message for a reason the rule answered; its own
// codes read like the built-in refusals, anything else is quoted.
func leavePolicyRefusal(reason string, lt map[string]any, plan leavePlan, limit int, available float64) string {
	name := conv.AsString(lt["name"])
	switch reason {
	case "short_notice":
		return fmt.Sprintf("%s needs %d days' notice.", name, limit)
	case "over_balance":
		return fmt.Sprintf("insufficient leave balance: %g working day(s) requested, %g %s day(s) available", plan.days, available, name)
	case "over_max_days":
		return fmt.Sprintf("%s requests may cover at most %d working days; split this one.", name, limit)
	case "":
		return "The company's leave policy does not allow this request."
	default:
		return fmt.Sprintf("The company's leave policy does not allow this request (%s).", strings.ReplaceAll(reason, "_", " "))
	}
}
