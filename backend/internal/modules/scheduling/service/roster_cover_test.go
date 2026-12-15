package service

import (
	"strings"
	"testing"
	"time"
)

func roleShift(id, employee, role, start, end string) WorkShift {
	s := shift(id, employee, start, end)
	s.Role = role
	return s
}

func candidate(t *testing.T, cs []CoverCandidate, id string) CoverCandidate {
	t.Helper()
	for _, c := range cs {
		if c.EmployeeID == id {
			return c
		}
	}
	t.Fatalf("no candidate %q in %+v", id, cs)
	return CoverCandidate{}
}

// The slot: Wednesday 2026-09-09, 09:00 to 17:00, on the till.
func TestRankCover(t *testing.T) {
	slot := CoverSlot{Start: at("2026-09-09 09:00"), End: at("2026-09-09 17:00"), Role: "Cashier"}
	shifts := []WorkShift{
		// amira: 16 hours this week, twice on the till.
		roleShift("a1", "amira", "cashier", "2026-09-07 09:00", "2026-09-07 17:00"),
		roleShift("a2", "amira", "cashier", "2026-09-08 09:00", "2026-09-08 17:00"),
		// basil: 8 hours this week, never on the till.
		roleShift("b1", "basil", "stock", "2026-09-07 09:00", "2026-09-07 17:00"),
		// carim: closed late the night before: 9 hours of rest.
		roleShift("c1", "carim", "cashier", "2026-09-08 16:00", "2026-09-09 00:00"),
		// dalia: already working then.
		roleShift("d1", "dalia", "stock", "2026-09-09 12:00", "2026-09-09 20:00"),
		// farah: 44 hours rostered, the slot would make 52.
		shift("f1", "farah", "2026-09-07 06:00", "2026-09-07 17:00"),
		shift("f2", "farah", "2026-09-08 06:00", "2026-09-08 17:00"),
		shift("f3", "farah", "2026-09-10 06:00", "2026-09-10 17:00"),
		shift("f4", "farah", "2026-09-11 06:00", "2026-09-11 17:00"),
	}
	leaves := []LeaveSpan{{EmployeeID: "ehab", Start: rosterDay("2026-09-09"), End: rosterDay("2026-09-09")}}
	employees := []string{"farah", "ehab", "dalia", "carim", "basil", "amira", "gamal", "amira", ""}

	got := RankCover(slot, employees, shifts, leaves, DefaultLaborRules(), time.UTC)
	order := make([]string, len(got))
	for i, c := range got {
		order[i] = c.EmployeeID
	}
	// Free and within the rules, fewest hours that week first (gamal 8, basil
	// 16, amira 24); then those it would push past a rule; busy or on leave last.
	want := "gamal,basil,amira,carim,farah,dalia,ehab"
	if strings.Join(order, ",") != want {
		t.Fatalf("order = %s, want %s", strings.Join(order, ","), want)
	}

	amira := candidate(t, got, "amira")
	if !amira.Eligible || amira.WeekHoursBefore != 16 || amira.WeekHoursAfter != 24 || amira.SameRoleShifts != 2 {
		t.Fatalf("amira = %+v", amira)
	}
	if amira.RestBeforeHours == nil || *amira.RestBeforeHours != 16 || amira.RestAfterHours != nil {
		t.Fatalf("amira rest = %v / %v, want 16 hours before and nothing after", amira.RestBeforeHours, amira.RestAfterHours)
	}
	if gamal := candidate(t, got, "gamal"); !gamal.Eligible || gamal.WeekHoursAfter != 8 || gamal.RestBeforeHours != nil {
		t.Fatalf("gamal = %+v", gamal)
	}

	carim := candidate(t, got, "carim")
	if carim.Eligible || carim.Busy || len(carim.Breaches) != 1 || carim.Breaches[0].Rule != RuleRest || carim.Breaches[0].Measured != 9 {
		t.Fatalf("carim = %+v, want one rest breach of 9 hours", carim)
	}
	farah := candidate(t, got, "farah")
	if farah.Eligible || len(farah.Breaches) != 1 || farah.Breaches[0].Rule != RuleWeeklyHours || farah.Breaches[0].Measured != 52 {
		t.Fatalf("farah = %+v, want one weekly breach at 52 hours", farah)
	}
	if farah.RestAfterHours == nil || *farah.RestAfterHours != 13 {
		t.Fatalf("farah rest after = %v, want 13 hours to Thursday 06:00", farah.RestAfterHours)
	}
	if dalia := candidate(t, got, "dalia"); !dalia.Busy || dalia.Eligible || len(dalia.Breaches) != 0 {
		t.Fatalf("dalia = %+v, want busy", dalia)
	}
	if ehab := candidate(t, got, "ehab"); !ehab.OnLeave || ehab.Eligible || ehab.Busy {
		t.Fatalf("ehab = %+v, want on leave", ehab)
	}
}

func TestRankCoverBreaksTiesByExperienceThenID(t *testing.T) {
	slot := CoverSlot{Start: at("2026-09-09 09:00"), End: at("2026-09-09 17:00"), Role: "barista"}
	shifts := []WorkShift{
		roleShift("x1", "xena", "Barista ", "2026-09-07 09:00", "2026-09-07 17:00"),
		roleShift("y1", "yara", "kitchen", "2026-09-07 09:00", "2026-09-07 17:00"),
		roleShift("w1", "wael", "kitchen", "2026-09-07 09:00", "2026-09-07 17:00"),
	}
	got := RankCover(slot, []string{"yara", "wael", "xena"}, shifts, nil, DefaultLaborRules(), nil)
	if got[0].EmployeeID != "xena" || got[1].EmployeeID != "wael" || got[2].EmployeeID != "yara" {
		t.Fatalf("order = %s, %s, %s; want xena (knows the role), then wael, yara by id", got[0].EmployeeID, got[1].EmployeeID, got[2].EmployeeID)
	}
	// A slot without a role counts no experience.
	if none := RankCover(CoverSlot{Start: slot.Start, End: slot.End}, []string{"xena"}, shifts, nil, DefaultLaborRules(), nil); none[0].SameRoleShifts != 0 {
		t.Fatalf("same-role shifts without a role = %d", none[0].SameRoleShifts)
	}
}

// A night slot that crosses into Monday counts only its Sunday hours in the
// slot's week.
func TestRankCoverCountsHoursInsideTheSlotsWeek(t *testing.T) {
	slot := CoverSlot{Start: at("2026-09-13 22:00"), End: at("2026-09-14 06:00")}
	shifts := []WorkShift{
		shift("p1", "pia", "2026-09-06 20:00", "2026-09-07 04:00"), // 4 hours fall on Monday the 7th
		shift("p2", "pia", "2026-09-15 09:00", "2026-09-15 17:00"), // next week
	}
	got := RankCover(slot, []string{"pia"}, shifts, nil, LaborRules{}, time.UTC)
	if got[0].WeekHoursBefore != 4 || got[0].WeekHoursAfter != 6 {
		t.Fatalf("week hours = %v then %v, want 4 then 6", got[0].WeekHoursBefore, got[0].WeekHoursAfter)
	}
}
