package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func f64(v float64) *float64 { return &v }
func intp(v int) *int        { return &v }

// rosterFixture is the base fixture (a draft schedule for 1-7 June 2026, a
// published one for the same week) with named employees and approved leave.
func rosterFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.repo.Seed("Employee",
		map[string]any{"id": "emp-2", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"first_name": "Basil", "last_name": "Nour", "job_title": "Cashier"},
		map[string]any{"id": "emp-3", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Carim Adel"},
		map[string]any{"id": "emp-archived", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"archived": true},
	)
	f.repo.Seed("LeaveRequest",
		map[string]any{"id": "l1", "tenant_id": tTenant, "company_id": tCompany, "employee_id": "emp-3",
			"status": "approved", "start_date": "2026-06-04", "end_date": "2026-06-05"},
		map[string]any{"id": "l2", "tenant_id": tTenant, "company_id": tCompany, "employee_id": "emp-2",
			"status": "pending", "start_date": "2026-06-01", "end_date": "2026-06-07"},
		map[string]any{"id": "l3", "tenant_id": tTenant, "company_id": "c2", "employee_id": "emp-2",
			"status": "approved", "start_date": "2026-06-01", "end_date": "2026-06-07"},
	)
	return f
}

func breachKeys(vs []Violation) string {
	keys := make([]string, len(vs))
	for i, v := range vs {
		keys[i] = v.EmployeeID + ":" + v.Rule + "@" + v.Day
	}
	return strings.Join(keys, " ")
}

func TestCheckSchedule(t *testing.T) {
	f := rosterFixture(t)
	// emp-1 closes late in the published week's schedule, then opens early in the draft.
	f.seedShift("pub-late", "sch-pub", "emp-1", "published", "2026-06-02T14:00:00Z", "2026-06-02T23:00:00Z")
	f.seedShift("early", "sch-draft", "emp-1", "draft", "2026-06-03T06:00:00Z", "2026-06-03T14:00:00Z")
	// emp-2 works one long day: 13 hours.
	f.seedShift("long", "sch-draft", "emp-2", "draft", "2026-06-02T07:00:00Z", "2026-06-02T20:00:00Z")
	// emp-3 is rostered on a day of approved leave, and on a clear day.
	f.seedShift("on-leave", "sch-draft", "emp-3", "draft", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	f.seedShift("clear", "sch-draft", "emp-3", "draft", "2026-06-06T09:00:00Z", "2026-06-06T17:00:00Z")
	// A cancelled shift counts for nothing.
	f.seedShift("cancelled", "sch-draft", "emp-2", "cancelled", "2026-06-03T00:00:00Z", "2026-06-03T23:00:00Z")

	got, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Rules != DefaultLaborRules() || got.Shifts != 4 || got.Hours != 37 {
		t.Fatalf("check = rules %+v, %d shifts, %v hours", got.Rules, got.Shifts, got.Hours)
	}
	want := "emp-1:rest@2026-06-03 emp-2:daily_hours@2026-06-02 emp-3:leave@2026-06-04"
	if breachKeys(got.Violations) != want {
		t.Fatalf("breaches = %s, want %s", breachKeys(got.Violations), want)
	}
	// The rest breach names the neighbouring schedule's shift too.
	if ids := strings.Join(got.Violations[0].ShiftIDs, ","); ids != "pub-late,early" || got.Violations[0].Measured != 7 {
		t.Fatalf("rest breach = %+v", got.Violations[0])
	}
	if len(got.Employees) != 3 {
		t.Fatalf("employees = %+v", got.Employees)
	}
	byID := map[string]EmployeeLoad{}
	for _, e := range got.Employees {
		byID[e.EmployeeID] = e
	}
	if e := byID["emp-3"]; e.Name != "Carim Adel" || e.Shifts != 2 || e.Hours != 16 || e.Breaches != 1 {
		t.Fatalf("emp-3 = %+v", e)
	}
	if e := byID["emp-2"]; e.Name != "Basil Nour" || e.Shifts != 1 || e.Hours != 13 {
		t.Fatalf("emp-2 = %+v", e)
	}

	// The published schedule holds the late shift; from its side the breach is the same one.
	pub, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-pub"})
	if err != nil || breachKeys(pub.Violations) != "emp-1:rest@2026-06-03" || pub.Shifts != 1 {
		t.Fatalf("published schedule = %s (%d shifts), %v", breachKeys(pub.Violations), pub.Shifts, err)
	}

	// Rules can be loosened or switched off for one check.
	loose, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft", Rules: &RulesInput{
		MinRestHours: f64(7), MaxDailyHours: f64(0),
	}})
	if err != nil || breachKeys(loose.Violations) != "emp-3:leave@2026-06-04" {
		t.Fatalf("loosened = %s, %v", breachKeys(loose.Violations), err)
	}
	if loose.Rules.MinRestHours != 7 || loose.Rules.MaxDailyHours != 0 || loose.Rules.MaxWeeklyHours != 48 {
		t.Fatalf("loosened rules = %+v", loose.Rules)
	}
}

func TestCheckSchedule_Refusals(t *testing.T) {
	f := rosterFixture(t)
	_, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{})
	assertCode(t, err, apperr.CodeValidation)
	_, err = f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "missing"})
	assertCode(t, err, apperr.CodeNotFound)
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tTenant, CompanyID: "c2", UserID: "u2"})
	_, err = f.svc.CheckSchedule(other, RosterCheckRequest{ID: "sch-draft"})
	assertCode(t, err, apperr.CodeNotFound)
	for name, rules := range map[string]RulesInput{
		"negative rest":      {MinRestHours: f64(-1)},
		"a 25-hour day":      {MaxDailyHours: f64(25)},
		"a 169-hour week":    {MaxWeeklyHours: f64(169)},
		"32 days in a row":   {MaxConsecutiveDays: intp(32)},
		"negative day count": {MaxConsecutiveDays: intp(-1)},
	} {
		if _, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft", Rules: &rules}); apperr.ToCode(err) != apperr.CodeValidation {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
	empty, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil || len(empty.Violations) != 0 || len(empty.Employees) != 0 || empty.Violations == nil || empty.Employees == nil {
		t.Fatalf("empty schedule = %+v, %v", empty, err)
	}
}

func TestFindShiftCover_ForAnExistingShift(t *testing.T) {
	f := rosterFixture(t)
	// emp-1 holds Thursday's till shift and needs replacing.
	f.repo.Seed("Shift", map[string]any{"id": "open", "tenant_id": tTenant, "company_id": tCompany, "schedule_id": "sch-draft",
		"employee_id": "emp-1", "status": "draft", "role": "Cashier",
		"shift_start": "2026-06-04T09:00:00Z", "shift_end": "2026-06-04T17:00:00Z"})
	// emp-2 closed late the night before.
	f.seedShift("b-late", "sch-draft", "emp-2", "draft", "2026-06-03T15:00:00Z", "2026-06-04T00:00:00Z")

	got, err := f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "open"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ShiftStart != "2026-06-04T09:00:00Z" || got.ShiftEnd != "2026-06-04T17:00:00Z" || got.Role != "Cashier" {
		t.Fatalf("slot = %+v", got)
	}
	// The holder, the terminated, the archived and the other company's employee are not weighed.
	ids := make([]string, len(got.Candidates))
	for i, c := range got.Candidates {
		ids[i] = c.EmployeeID
	}
	if strings.Join(ids, ",") != "emp-2,emp-3" || got.Considered != 2 || got.Eligible != 0 {
		t.Fatalf("candidates = %v (considered %d, eligible %d)", ids, got.Considered, got.Eligible)
	}
	basil, carim := got.Candidates[0], got.Candidates[1]
	if basil.Name != "Basil Nour" || basil.JobTitle != "Cashier" || basil.Eligible || len(basil.Breaches) != 1 ||
		basil.Breaches[0].Rule != RuleRest || basil.Breaches[0].Measured != 9 {
		t.Fatalf("basil = %+v", basil)
	}
	if !carim.OnLeave || carim.Eligible || carim.Name != "Carim Adel" {
		t.Fatalf("carim = %+v, want on approved leave", carim)
	}

	// With a 9-hour rest rule Basil can take it; the shift being covered never counts against anyone.
	relaxed, err := f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "open", Rules: &RulesInput{MinRestHours: f64(9)}, Limit: 1})
	if err != nil || relaxed.Eligible != 1 || len(relaxed.Candidates) != 1 || !relaxed.Candidates[0].Eligible ||
		relaxed.Candidates[0].EmployeeID != "emp-2" || relaxed.Considered != 2 {
		t.Fatalf("relaxed = %+v, %v", relaxed, err)
	}
	if relaxed.Candidates[0].WeekHoursBefore != 9 || relaxed.Candidates[0].WeekHoursAfter != 17 {
		t.Fatalf("week hours = %v then %v, want 9 then 17", relaxed.Candidates[0].WeekHoursBefore, relaxed.Candidates[0].WeekHoursAfter)
	}
}

func TestFindShiftCover_ForANewShift(t *testing.T) {
	f := rosterFixture(t)
	got, err := f.svc.FindShiftCover(f.ctx, CoverRequest{
		ScheduleID: "sch-draft", ShiftStart: "2026-06-02T09:00:00+03:00", ShiftEnd: "2026-06-02T17:00:00+03:00", Role: " Stock ",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nobody is rostered: everyone still employed is free, ordered by id.
	if got.ShiftStart != "2026-06-02T06:00:00Z" || got.Role != "Stock" || got.Eligible != 3 || len(got.Candidates) != 3 ||
		got.Candidates[0].EmployeeID != "emp-1" {
		t.Fatalf("new shift cover = %+v", got)
	}

	cases := map[string]CoverRequest{
		"no schedule":            {ShiftStart: "2026-06-02T09:00:00Z", ShiftEnd: "2026-06-02T17:00:00Z"},
		"no times":               {ScheduleID: "sch-draft"},
		"end before start":       {ScheduleID: "sch-draft", ShiftStart: "2026-06-02T17:00:00Z", ShiftEnd: "2026-06-02T09:00:00Z"},
		"outside the schedule":   {ScheduleID: "sch-draft", ShiftStart: "2026-06-09T09:00:00Z", ShiftEnd: "2026-06-09T17:00:00Z"},
		"a limit past the bound": {ScheduleID: "sch-draft", ShiftStart: "2026-06-02T09:00:00Z", ShiftEnd: "2026-06-02T17:00:00Z", Limit: 101},
	}
	for name, req := range cases {
		if _, err := f.svc.FindShiftCover(f.ctx, req); apperr.ToCode(err) != apperr.CodeValidation {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
	_, err = f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "missing"})
	assertCode(t, err, apperr.CodeNotFound)
	f.seedShift("gone", "sch-draft", "emp-1", "cancelled", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	_, err = f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "gone"})
	assertCode(t, err, apperr.CodeConflict)
}

// The roster reads are registered read-only behind view permissions and take
// strict payloads.
func TestRosterFunctions(t *testing.T) {
	f := rosterFixture(t)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, f.svc)
	for fn, resource := range map[string]string{"checkSchedule": "schedule", "findShiftCover": "shift"} {
		perm, _ := reg.GetPermission(fn)
		if perm.Resource != resource || perm.Action != "view" || !reg.IsReadOnly(fn) {
			t.Fatalf("%s = %+v read-only %v, want %s:view read-only", fn, perm, reg.IsReadOnly(fn), resource)
		}
	}
	raw, _ := json.Marshal(map[string]any{"id": "sch-draft", "rules": map[string]any{"max_weekly_hours": 40}})
	out, err := reg.Dispatch(f.ctx, "checkSchedule", raw)
	if err != nil {
		t.Fatal(err)
	}
	if check, ok := out.(*RosterCheck); !ok || check.Rules.MaxWeeklyHours != 40 || check.Rules.MinRestHours != 11 {
		t.Fatalf("checkSchedule = %#v", out)
	}
	raw, _ = json.Marshal(map[string]any{"id": "sch-draft", "force": true})
	if _, err := reg.Dispatch(f.ctx, "checkSchedule", raw); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("unknown field: err = %v, want a bad request", err)
	}
}
