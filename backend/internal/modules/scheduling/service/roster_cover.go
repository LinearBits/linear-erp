package service

import (
	"sort"
	"strings"
	"time"
)

// coverShiftID stands for the shift being filled while a candidate's roster
// is checked with it added.
const coverShiftID = "__cover__"

// CoverSlot is a shift that needs someone.
type CoverSlot struct {
	Start, End time.Time
	Role       string
}

// CoverCandidate is one employee weighed for a slot.
type CoverCandidate struct {
	EmployeeID string `json:"employee_id"`
	// Eligible: free at that time, not on leave, and taking the shift breaks
	// no rule.
	Eligible bool `json:"eligible"`
	// Busy: already on a shift that overlaps the slot.
	Busy bool `json:"busy"`
	// OnLeave: on approved leave during the slot.
	OnLeave bool `json:"on_leave"`
	// Breaches are the rules taking the shift would break.
	Breaches []Violation `json:"breaches"`
	// WeekHoursBefore and WeekHoursAfter are the hours rostered in the slot's
	// week without and with the shift.
	WeekHoursBefore float64 `json:"week_hours_before"`
	WeekHoursAfter  float64 `json:"week_hours_after"`
	// RestBeforeHours and RestAfterHours are the gaps to the neighbouring
	// shifts; nil when there is none within the days read.
	RestBeforeHours *float64 `json:"rest_before_hours"`
	RestAfterHours  *float64 `json:"rest_after_hours"`
	// SameRoleShifts counts the shifts in the days read that had the slot's
	// role: how used to it the employee is.
	SameRoleShifts int `json:"same_role_shifts"`
}

// RankCover weighs every employee for the slot against their own shifts and
// leave, best first: those who can take it without breaking a rule, the one
// with the fewest hours that week first (so cover is shared out), then the
// one who has worked the role most. Those who cannot follow, fewest breaches
// first, with anyone busy or on leave last.
func RankCover(slot CoverSlot, employees []string, shifts []WorkShift, leaves []LeaveSpan, rules LaborRules, loc *time.Location) []CoverCandidate {
	return RankCoverWithRules(slot, employees, shifts, leaves, func(string, []WorkShift) LaborRules { return rules }, loc)
}

// RankCoverWithRules ranks cover candidates using per-employee LaborRules
// resolved from each candidate and the shifts they would hold with the slot.
func RankCoverWithRules(slot CoverSlot, employees []string, shifts []WorkShift, leaves []LeaveSpan, rulesFor func(employeeID string, shifts []WorkShift) LaborRules, loc *time.Location) []CoverCandidate {
	if loc == nil {
		loc = time.UTC
	}
	own := map[string][]WorkShift{}
	for _, s := range shifts {
		own[s.EmployeeID] = append(own[s.EmployeeID], s)
	}
	leaveOf := map[string][]LeaveSpan{}
	for _, l := range leaves {
		leaveOf[l.EmployeeID] = append(leaveOf[l.EmployeeID], l)
	}
	role := strings.ToLower(strings.TrimSpace(slot.Role))
	monday := weekStart(workDay(slot.Start, loc))
	weekFrom := time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, loc)
	weekTo := time.Date(monday.Year(), monday.Month(), monday.Day()+7, 0, 0, 0, 0, loc)
	within := func(start, end time.Time) float64 {
		if start.Before(weekFrom) {
			start = weekFrom
		}
		if end.After(weekTo) {
			end = weekTo
		}
		if !end.After(start) {
			return 0
		}
		return end.Sub(start).Hours()
	}

	out := make([]CoverCandidate, 0, len(employees))
	seen := map[string]bool{}
	for _, id := range employees {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		c := CoverCandidate{EmployeeID: id, Breaches: []Violation{}}
		var before float64
		for _, s := range own[id] {
			before += within(s.Start, s.End)
			if s.Start.Before(slot.End) && slot.Start.Before(s.End) {
				c.Busy = true
			}
			if role != "" && strings.ToLower(strings.TrimSpace(s.Role)) == role {
				c.SameRoleShifts++
			}
			if !s.End.After(slot.Start) {
				if gap := hours(slot.Start.Sub(s.End)); c.RestBeforeHours == nil || gap < *c.RestBeforeHours {
					c.RestBeforeHours = &gap
				}
			}
			if !s.Start.Before(slot.End) {
				if gap := hours(s.Start.Sub(slot.End)); c.RestAfterHours == nil || gap < *c.RestAfterHours {
					c.RestAfterHours = &gap
				}
			}
		}
		c.WeekHoursBefore = hours(time.Duration(before * float64(time.Hour)))
		c.WeekHoursAfter = hours(time.Duration((before + within(slot.Start, slot.End)) * float64(time.Hour)))

		if !c.Busy {
			with := append(append([]WorkShift{}, own[id]...), WorkShift{
				ID: coverShiftID, EmployeeID: id, Start: slot.Start, End: slot.End, Role: slot.Role,
			})
			empRules := DefaultLaborRules()
			if rulesFor != nil {
				empRules = rulesFor(id, with)
			}
			for _, v := range CheckRoster(with, leaveOf[id], empRules, loc) {
				if !containsID(v.ShiftIDs, coverShiftID) {
					continue
				}
				if v.Rule == RuleLeave {
					c.OnLeave = true
				}
				c.Breaches = append(c.Breaches, v)
			}
		}
		c.Eligible = !c.Busy && len(c.Breaches) == 0
		out = append(out, c)
	}

	// Unavailable outranks any number of breaches: nobody can work two shifts
	// at once or be called in from leave.
	rank := func(c CoverCandidate) int {
		switch {
		case c.Eligible:
			return 0
		case c.Busy || c.OnLeave:
			return 2
		default:
			return 1
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if len(a.Breaches) != len(b.Breaches) {
			return len(a.Breaches) < len(b.Breaches)
		}
		if a.WeekHoursAfter != b.WeekHoursAfter {
			return a.WeekHoursAfter < b.WeekHoursAfter
		}
		if a.SameRoleShifts != b.SameRoleShifts {
			return a.SameRoleShifts > b.SameRoleShifts
		}
		return a.EmployeeID < b.EmployeeID
	})
	return out
}

func containsID(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
