package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// namedBreaches is how many breaches a refusal spells out; the roster check
// lists them all.
const namedBreaches = 5

// ownRuleBreaches holds the saved shifts of schedule against the limits the
// company's own scheduling.roster_policy states, together with each employee's
// other live shifts, as the roster check counts them. Every breach that
// involves a saved shift is returned as a sentence.
//
// The built-in limits bind nobody, so a company without a rule of its own gets
// none: its roster check reports them and the planner decides.
//
// worseOnly leaves out what the shifts stored so far break at least as badly:
// shortening one shift of a week that is far too long must stay possible.
func ownRuleBreaches(ctx context.Context, port plugincaps.CRUDPort, schedule map[string]any, saved []WorkShift, worseOnly bool) ([]string, error) {
	period, err := periodOf(schedule)
	if err != nil {
		return nil, err
	}
	scope, scheduleID := scopeOf(schedule), conv.AsString(schedule["id"])
	savedIDs := map[string]bool{}
	byEmployee := map[string][]WorkShift{}
	var employees []string
	for _, shift := range saved {
		savedIDs[shift.ID] = true
		if byEmployee[shift.EmployeeID] == nil {
			employees = append(employees, shift.EmployeeID)
		}
		byEmployee[shift.EmployeeID] = append(byEmployee[shift.EmployeeID], shift)
	}
	slices.Sort(employees)

	policies := rosterPolicies(ctx)
	deptNames := departmentNames(ctx, port, scope)
	scheduleDept := resolveDepartment(schedule, deptNames)
	var out []string
	for _, employeeID := range employees {
		row, err := port.Get(ctx, "Employee", employeeID)
		if err != nil {
			return nil, err
		}
		employee := personOf(row, deptNames)
		ask := func(shifts []WorkShift) rosterPolicyAnswer {
			return policies(policyInputs(employee, shifts, scheduleID, scheduleDept, period.loc))
		}
		stored, shifts := []WorkShift(nil), byEmployee[employeeID]
		answer := ask(shifts)
		if !answer.own {
			return nil, nil
		}
		// The shifts around may change what the rule is asked, a night shift
		// among them for one, and with it how far around it looks.
		for margin := time.Duration(0); margin < rosterMargin(answer.binding); answer = ask(shifts) {
			margin = rosterMargin(answer.binding)
			if stored, err = liveShiftsBetween(ctx, port, scope, employeeID, period.start.Add(-margin), period.end.Add(margin)); err != nil {
				return nil, err
			}
			shifts = slices.Clone(byEmployee[employeeID])
			for _, shift := range stored {
				if !savedIDs[shift.ID] {
					shifts = append(shifts, shift)
				}
			}
		}
		before := map[string]float64{}
		if worseOnly {
			for _, v := range CheckRoster(stored, nil, answer.binding, period.loc) {
				before[v.Rule+v.Day] = v.Measured
			}
		}
		for _, v := range CheckRoster(shifts, nil, answer.binding, period.loc) {
			if !slices.ContainsFunc(v.ShiftIDs, func(id string) bool { return savedIDs[id] }) {
				continue
			}
			if was, broken := before[v.Rule+v.Day]; broken && !v.worseThan(was) {
				continue
			}
			out = append(out, firstNonEmpty(employee.name, "The employee")+": "+v.Message)
		}
	}
	return out, nil
}

// worseThan reports whether the breach goes further than measured did: less
// rest, or more hours or days.
func (v Violation) worseThan(measured float64) bool {
	if v.Rule == RuleRest {
		return v.Measured < measured
	}
	return v.Measured > measured
}

// requireRosterPolicyForShift refuses a shift that breaks the company's own
// roster rule, or breaks it further than the shifts stored so far do.
func requireRosterPolicyForShift(ctx context.Context, port plugincaps.CRUDPort, schedule map[string]any, shift WorkShift) error {
	breaches, err := ownRuleBreaches(ctx, port, schedule, []WorkShift{shift}, true)
	if err != nil || len(breaches) == 0 {
		return err
	}
	return logicinvoke.Refused(ctx, schedulingRosterPolicyLogicKey, apperr.Validation(
		"the roster rule does not allow this shift. "+breachText(breaches)+". Change its times or give it to someone else"))
}

// requireRosterPolicyForSchedule refuses to publish shifts that break the
// company's own roster rule.
func requireRosterPolicyForSchedule(ctx context.Context, port plugincaps.CRUDPort, schedule map[string]any, shifts []map[string]any) error {
	saved := make([]WorkShift, 0, len(shifts))
	for _, row := range shifts {
		shift, err := workShiftOf(row)
		if err != nil {
			return err
		}
		saved = append(saved, shift)
	}
	breaches, err := ownRuleBreaches(ctx, port, schedule, saved, false)
	if err != nil || len(breaches) == 0 {
		return err
	}
	return logicinvoke.Refused(ctx, schedulingRosterPolicyLogicKey, apperr.Validation(
		"the roster rule does not allow this schedule. "+breachText(breaches)+". Change these shifts, then publish again"))
}

func breachText(breaches []string) string {
	if more := len(breaches) - namedBreaches; more > 0 {
		return strings.Join(breaches[:namedBreaches], ". ") + fmt.Sprintf(". %d more are in the roster check", more)
	}
	return strings.Join(breaches, ". ")
}
