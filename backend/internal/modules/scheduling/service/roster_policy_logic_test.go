package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type recordedPolicyInput struct {
	role, dept, empType string
	night               bool
}

type stubRosterPolicyRunner struct {
	out map[string]any
	fn  func(in map[string]any) map[string]any
	// source is who wrote the rule: the company unless a test says otherwise.
	source string
	// failed is the error of a rule in which no row answers.
	failed string
	inputs []recordedPolicyInput
}

func (s *stubRosterPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != schedulingRosterPolicyLogicKey {
		return &runner.Result{}, nil
	}
	night, _ := input["is_night_shift"].(bool)
	s.inputs = append(s.inputs, recordedPolicyInput{
		role:    toString(input["employee_role"]),
		dept:    toString(input["department"]),
		empType: toString(input["employment_type"]),
		night:   night,
	})
	out := s.out
	if s.fn != nil {
		out = s.fn(input)
	}
	source := s.source
	if source == "" {
		source = "company"
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": source, "revision": 1}, Error: s.failed}, nil
}
func (*stubRosterPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubRosterPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func toString(v any) string {
	str, _ := v.(string)
	return str
}

func TestLaborRulesFromPolicy(t *testing.T) {
	exec := &stubRosterPolicyRunner{out: map[string]any{
		"min_rest_hours":       12.0,
		"max_daily_hours":      10.0,
		"max_weekly_hours":     40.0,
		"max_consecutive_days": 5.0,
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	got := laborRulesFromPolicy(context.Background(), "Cashier", "Ops", "Part_Time", true)
	if got.MinRestHours != 12 || got.MaxDailyHours != 10 || got.MaxWeeklyHours != 40 || got.MaxConsecutiveDays != 5 {
		t.Fatalf("unexpected labor rules: %+v", got)
	}
	if len(exec.inputs) != 1 || exec.inputs[0] != (recordedPolicyInput{role: "cashier", dept: "ops", empType: "part_time", night: true}) {
		t.Fatalf("recorded inputs = %+v", exec.inputs)
	}
}

func TestShiftIsNight(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		name       string
		start, end string
		want       bool
	}{
		{"day", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z", false},
		{"late closing 23:00", "2026-06-02T14:00:00Z", "2026-06-02T23:00:00Z", false},
		{"late closing midnight", "2026-06-02T15:00:00Z", "2026-06-03T00:00:00Z", false},
		{"overnight 22-06", "2026-06-02T22:00:00Z", "2026-06-03T06:00:00Z", true},
		{"early hours 00-06", "2026-06-03T00:00:00Z", "2026-06-03T06:00:00Z", true},
	}
	for _, tc := range cases {
		st, _ := time.Parse(time.RFC3339, tc.start)
		en, _ := time.Parse(time.RFC3339, tc.end)
		if got := shiftIsNight(st, en, utc); got != tc.want {
			t.Errorf("%s (%s..%s) = %v, want %v", tc.name, tc.start, tc.end, got, tc.want)
		}
	}
}

func newDefaultRosterPolicyStub() *stubRosterPolicyRunner {
	return &stubRosterPolicyRunner{fn: func(in map[string]any) map[string]any {
		if night, _ := in["is_night_shift"].(bool); night {
			return map[string]any{
				"min_rest_hours": 12.0, "max_daily_hours": 10.0, "max_weekly_hours": 40.0, "max_consecutive_days": 5.0,
			}
		}
		if toString(in["employment_type"]) == "part_time" {
			return map[string]any{
				"min_rest_hours": 11.0, "max_daily_hours": 8.0, "max_weekly_hours": 30.0, "max_consecutive_days": 5.0,
			}
		}
		return map[string]any{
			"min_rest_hours": 11.0, "max_daily_hours": 12.0, "max_weekly_hours": 48.0, "max_consecutive_days": 6.0,
		}
	}}
}

func TestCheckSchedule_EnforcesPerEmployeeRosterPolicy(t *testing.T) {
	exec := newDefaultRosterPolicyStub()
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	f := newFixture(t)
	f.repo.Seed("Department", map[string]any{"id": "dept-retail", "tenant_id": tTenant, "company_id": tCompany, "name": "Retail"})
	f.repo.Seed("Employee",
		map[string]any{"id": "emp-pt", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Part Timer", "job_title": "Cashier", "department_id": "dept-retail", "employment_type": "part_time"},
		map[string]any{"id": "emp-night", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Night Owl", "job_title": "Guard", "employment_type": "full_time"},
	)
	// Part-time employee works 35h total with a 9h day (exceeds 8h daily and 30h weekly part-time caps).
	f.seedShift("pt-1", "sch-draft", "emp-pt", "draft", "2026-06-01T09:00:00Z", "2026-06-01T18:00:00Z")
	f.seedShift("pt-2", "sch-draft", "emp-pt", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("pt-3", "sch-draft", "emp-pt", "draft", "2026-06-03T09:00:00Z", "2026-06-03T18:00:00Z")
	f.seedShift("pt-4", "sch-draft", "emp-pt", "draft", "2026-06-04T09:00:00Z", "2026-06-04T18:00:00Z")

	// Full-time employee works the exact same daytime pattern -> no breaches.
	f.seedShift("ft-1", "sch-draft", "emp-1", "draft", "2026-06-01T09:00:00Z", "2026-06-01T18:00:00Z")
	f.seedShift("ft-2", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("ft-3", "sch-draft", "emp-1", "draft", "2026-06-03T09:00:00Z", "2026-06-03T18:00:00Z")
	f.seedShift("ft-4", "sch-draft", "emp-1", "draft", "2026-06-04T09:00:00Z", "2026-06-04T18:00:00Z")

	// Night employee ends night shift at 06:00 and starts again at 17:30 (11.5h rest < 12h night rest policy).
	f.seedShift("n-1", "sch-draft", "emp-night", "draft", "2026-06-01T22:00:00Z", "2026-06-02T06:00:00Z")
	f.seedShift("n-2", "sch-draft", "emp-night", "draft", "2026-06-02T17:30:00Z", "2026-06-03T01:30:00Z")

	got, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil {
		t.Fatalf("CheckSchedule: %v", err)
	}
	keys := breachKeys(got.Violations)
	for _, want := range []string{"emp-pt:daily_hours@2026-06-01", "emp-pt:weekly_hours@2026-06-01", "emp-night:rest@2026-06-02"} {
		if !strings.Contains(keys, want) {
			t.Fatalf("missing violation %q in %q", want, keys)
		}
	}
	if strings.Contains(keys, "emp-1:") {
		t.Fatalf("full-time employee should have no breaches, got %q", keys)
	}

	var sawPT, sawNight bool
	for _, in := range exec.inputs {
		if in.empType == "part_time" && in.dept == "retail" && in.role == "cashier" && !in.night {
			sawPT = true
		}
		if in.night && in.role == "guard" {
			sawNight = true
		}
	}
	if !sawPT || !sawNight {
		t.Fatalf("expected part-time and night policy inputs, got %+v", exec.inputs)
	}
}

func TestFindShiftCover_EnforcesSlotAndCandidatePolicy(t *testing.T) {
	exec := newDefaultRosterPolicyStub()
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	f := newFixture(t)
	f.repo.Seed("Employee",
		map[string]any{"id": "emp-pt", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Part Timer", "job_title": "Cashier", "employment_type": "part_time"},
		map[string]any{"id": "emp-ft", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Full Timer", "job_title": "Cashier", "employment_type": "full_time"},
	)
	// Both emp-pt and emp-ft already have 24h this week; an 8h cover slot puts them at 32h (breaches part-time 30h limit only).
	for _, id := range []string{"emp-pt", "emp-ft"} {
		f.seedShift(id+"-1", "sch-draft", id, "draft", "2026-06-01T09:00:00Z", "2026-06-01T17:00:00Z")
		f.seedShift(id+"-2", "sch-draft", id, "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
		f.seedShift(id+"-3", "sch-draft", id, "draft", "2026-06-03T09:00:00Z", "2026-06-03T17:00:00Z")
	}
	f.repo.Seed("Shift", map[string]any{
		"id": "open-day", "tenant_id": tTenant, "company_id": tCompany, "schedule_id": "sch-draft",
		"employee_id": "emp-1", "status": "draft", "role": "Cashier",
		"shift_start": "2026-06-05T09:00:00Z", "shift_end": "2026-06-05T17:00:00Z",
	})

	dayCover, err := f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "open-day"})
	if err != nil {
		t.Fatalf("FindShiftCover day: %v", err)
	}
	ftCand := candidateFromNamed(t, dayCover.Candidates, "emp-ft")
	ptCand := candidateFromNamed(t, dayCover.Candidates, "emp-pt")
	if !ftCand.Eligible {
		t.Fatalf("full-time candidate should be eligible, got %+v", ftCand)
	}
	if ptCand.Eligible || len(ptCand.Breaches) != 1 || ptCand.Breaches[0].Rule != RuleWeeklyHours || ptCand.Breaches[0].Limit != 30 {
		t.Fatalf("part-time candidate should fail 30h weekly policy, got %+v", ptCand)
	}

	// Night shift cover resolves slot Rules from night-shift policy (12h rest, 40h week).
	nightCover, err := f.svc.FindShiftCover(f.ctx, CoverRequest{
		ScheduleID: "sch-draft", ShiftStart: "2026-06-05T22:00:00Z", ShiftEnd: "2026-06-06T06:00:00Z", Role: "Security",
	})
	if err != nil {
		t.Fatalf("FindShiftCover night: %v", err)
	}
	if nightCover.Rules.MinRestHours != 12 || nightCover.Rules.MaxWeeklyHours != 40 {
		t.Fatalf("night slot rules = %+v, want MinRestHours=12 MaxWeeklyHours=40", nightCover.Rules)
	}
}

func candidateFromNamed(t *testing.T, cs []NamedCandidate, id string) NamedCandidate {
	t.Helper()
	for _, c := range cs {
		if c.EmployeeID == id {
			return c
		}
	}
	t.Fatalf("candidate %q not found in %+v", id, cs)
	return NamedCandidate{}
}
