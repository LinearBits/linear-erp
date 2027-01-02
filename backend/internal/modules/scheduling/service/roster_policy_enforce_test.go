package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

func rosterRule(t *testing.T, rule *stubRosterPolicyRunner) {
	t.Helper()
	runner.Register(rule)
	t.Cleanup(func() { runner.Register(nil) })
}

// fortyHours is a week of four ten-hour days for emp-2 in the draft schedule.
func fortyHours(f *fixture) {
	for _, day := range []string{"01", "02", "03", "04"} {
		f.seedShift("w-"+day, "sch-draft", "emp-2", "draft", "2026-06-"+day+"T08:00:00Z", "2026-06-"+day+"T18:00:00Z")
	}
}

func wantRefusal(t *testing.T, err error, parts ...string) {
	t.Helper()
	assertCode(t, err, apperr.CodeValidation)
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("refusal = %q, want it to say %q", err, part)
		}
	}
}

// Only a rule the company wrote binds. With the built-in limits, or none, the
// planner saves the same shift: the roster check tells them about it.
func TestShiftPastTheRosterLimit(t *testing.T) {
	late := func() map[string]any {
		return newShiftDoc("sch-draft", "emp-2", "2026-06-05T08:00:00Z", "2026-06-05T12:00:00Z")
	}
	t.Run("no rule engine", func(t *testing.T) {
		f := rosterFixture(t)
		fortyHours(f)
		if err := f.svc.BeforeShiftCreate(f.ctx, late()); err != nil {
			t.Fatal(err)
		}
	})
	for source, refused := range map[string]bool{"company": true, "tenant": true, "platform": false} {
		t.Run(source, func(t *testing.T) {
			f := rosterFixture(t)
			fortyHours(f)
			rosterRule(t, &stubRosterPolicyRunner{source: source, out: map[string]any{"max_weekly_hours": 40.0}})
			err := f.svc.BeforeShiftCreate(f.ctx, late())
			if !refused {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantRefusal(t, err, "Basil Nour", "44 hours in the week of 2026-06-01", "the limit is 40")
			// Within the limit the rule says nothing.
			if err := f.svc.BeforeShiftCreate(f.ctx, newShiftDoc("sch-draft", "emp-3", "2026-06-05T08:00:00Z", "2026-06-05T12:00:00Z")); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("a rule that cannot answer binds nobody", func(t *testing.T) {
		f := rosterFixture(t)
		fortyHours(f)
		rosterRule(t, &stubRosterPolicyRunner{failed: "no rule decided"})
		if err := f.svc.BeforeShiftCreate(f.ctx, late()); err != nil {
			t.Fatal(err)
		}
	})
}

// The rule names a weekly limit only: the built-in eleven hours of rest are
// the roster check's, not a limit the company set.
func TestARosterRuleBindsOnlyTheLimitsItNames(t *testing.T) {
	f := rosterFixture(t)
	f.seedShift("late", "sch-draft", "emp-1", "draft", "2026-06-02T14:00:00Z", "2026-06-02T23:00:00Z")
	early := func() map[string]any {
		return newShiftDoc("sch-draft", "emp-1", "2026-06-03T06:00:00Z", "2026-06-03T14:00:00Z")
	}
	rule := &stubRosterPolicyRunner{out: map[string]any{"max_weekly_hours": 40.0}}
	rosterRule(t, rule)
	if err := f.svc.BeforeShiftCreate(f.ctx, early()); err != nil {
		t.Fatal(err)
	}
	rule.out["min_rest_hours"] = 11.0
	wantRefusal(t, f.svc.BeforeShiftCreate(f.ctx, early()), "7 hours of rest before the shift on 2026-06-03", "11 are required")
}

// A neighboring schedule's shifts count, and so does the night shift among
// them: the rule is asked about the employee's whole roster, as the check is.
func TestARosterRuleCountsTheShiftsAroundTheSavedOne(t *testing.T) {
	f := rosterFixture(t)
	f.seedShift("pub-night", "sch-pub", "emp-1", "published", "2026-06-02T22:00:00Z", "2026-06-03T06:00:00Z")
	rule := &stubRosterPolicyRunner{fn: func(in map[string]any) map[string]any {
		if night, _ := in["is_night_shift"].(bool); night {
			return map[string]any{"max_weekly_hours": 48.0, "min_rest_hours": 12.0}
		}
		return map[string]any{"max_weekly_hours": 48.0}
	}}
	rosterRule(t, rule)
	err := f.svc.BeforeShiftCreate(f.ctx, newShiftDoc("sch-draft", "emp-1", "2026-06-03T17:30:00Z", "2026-06-03T23:30:00Z"))
	wantRefusal(t, err, "11.50 hours of rest before the shift on 2026-06-03", "12 are required")
}

// An edit is held to the rule when it changes who works or when, and never
// for a breach it does not make worse.
func TestEditingAShiftUnderARosterRule(t *testing.T) {
	setup := func(t *testing.T) *fixture {
		f := rosterFixture(t)
		fortyHours(f)
		f.seedShift("extra", "sch-draft", "emp-2", "draft", "2026-06-05T08:00:00Z", "2026-06-05T18:00:00Z")
		rosterRule(t, &stubRosterPolicyRunner{out: map[string]any{"max_weekly_hours": 40.0}})
		return f
	}
	edit := func(t *testing.T, f *fixture, change map[string]any) error {
		t.Helper()
		doc := map[string]any{}
		for k, v := range f.get(t, "Shift", "extra") {
			doc[k] = v
		}
		for k, v := range change {
			doc[k] = v
		}
		return f.svc.BeforeShiftUpdate(f.ctx, "extra", doc)
	}
	allowed := map[string]map[string]any{
		"a note":                     {"location": "Front till"},
		"a shorter shift":            {"shift_end": "2026-06-05T12:00:00Z"},
		"somebody who has the hours": {"employee_id": "emp-3"},
	}
	for name, change := range allowed {
		t.Run(name, func(t *testing.T) {
			if err := edit(t, setup(t), change); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("a longer shift", func(t *testing.T) {
		wantRefusal(t, edit(t, setup(t), map[string]any{"shift_end": "2026-06-05T20:00:00Z"}), "52 hours", "the limit is 40")
	})
	t.Run("handed to somebody already at the limit", func(t *testing.T) {
		f := setup(t)
		f.seedShift("theirs", "sch-pub", "emp-1", "published", "2026-06-03T00:00:00Z", "2026-06-03T23:00:00Z")
		f.seedShift("theirs-2", "sch-pub", "emp-1", "published", "2026-06-04T12:00:00Z", "2026-06-05T00:00:00Z")
		wantRefusal(t, edit(t, f, map[string]any{"employee_id": "emp-1"}), "45 hours", "the limit is 40")
	})
}

func TestPublishingUnderARosterRule(t *testing.T) {
	setup := func(t *testing.T) *fixture {
		f := rosterFixture(t)
		fortyHours(f)
		f.seedShift("extra", "sch-draft", "emp-2", "draft", "2026-06-05T08:00:00Z", "2026-06-05T12:00:00Z")
		f.seedShift("fine", "sch-draft", "emp-3", "draft", "2026-06-05T08:00:00Z", "2026-06-05T12:00:00Z")
		return f
	}
	t.Run("the company's rule stops it", func(t *testing.T) {
		f := setup(t)
		rosterRule(t, &stubRosterPolicyRunner{out: map[string]any{"max_weekly_hours": 40.0}})
		_, err := f.svc.PublishSchedule(f.ctx, "sch-draft")
		wantRefusal(t, err, "Basil Nour: 44 hours in the week of 2026-06-01; the limit is 40", "then publish again")
		if strings.Contains(err.Error(), "Carim") {
			t.Fatalf("refusal names somebody within the limit: %v", err)
		}
		if got := f.get(t, "Schedule", "sch-draft")["status"]; got != "draft" {
			t.Fatalf("schedule = %v, want it to stay a draft", got)
		}
		if got := f.get(t, "Shift", "fine")["status"]; got != "draft" {
			t.Fatalf("shift = %v, want it to stay a draft", got)
		}
	})
	t.Run("the built-in limits do not", func(t *testing.T) {
		f := setup(t)
		rosterRule(t, &stubRosterPolicyRunner{source: "platform", out: map[string]any{"max_weekly_hours": 40.0}})
		if _, err := f.svc.PublishSchedule(f.ctx, "sch-draft"); err != nil {
			t.Fatal(err)
		}
		if got := f.get(t, "Shift", "extra")["status"]; got != "published" {
			t.Fatalf("shift = %v, want published", got)
		}
	})
	t.Run("a long list is cut short", func(t *testing.T) {
		f := setup(t)
		rosterRule(t, &stubRosterPolicyRunner{out: map[string]any{"max_weekly_hours": 1.0, "max_daily_hours": 1.0}})
		_, err := f.svc.PublishSchedule(f.ctx, "sch-draft")
		wantRefusal(t, err, "3 more are in the roster check")
	})
}

func TestPublishScheduleChecksLaterEmployeesWhenFirstHasNoCompanyRule(t *testing.T) {
	f := rosterFixture(t)
	// Seed multiple active employees under a non-company ("platform") rule so an earlier map key
	// hits !answer.own before visiting emp-2 (who holds a breaching company rule).
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("emp-p%d", i)
		f.repo.Seed("Employee", map[string]any{
			"id": id, "tenant_id": tTenant, "company_id": tCompany, "employment_status": "active",
			"full_name": "Platform " + id, "job_title": "Greeter",
		})
		f.seedShift(id+"-s", "sch-draft", id, "draft", "2026-06-01T08:00:00Z", "2026-06-01T16:00:00Z")
	}
	fortyHours(f)
	f.seedShift("w-extra", "sch-draft", "emp-2", "draft", "2026-06-05T08:00:00Z", "2026-06-05T12:00:00Z")

	runner.Register(&stubPerEmployeePolicy{fn: func(in map[string]any) (string, map[string]any) {
		if in["employee_role"] == "cashier" {
			return "company", map[string]any{"max_weekly_hours": 40.0}
		}
		return "platform", map[string]any{"max_weekly_hours": 1.0}
	}})
	t.Cleanup(func() { runner.Register(nil) })

	_, err := f.svc.PublishSchedule(f.ctx, "sch-draft")
	wantRefusal(t, err, "Basil Nour", "44 hours in the week of 2026-06-01", "the limit is 40")
}

type stubPerEmployeePolicy struct {
	fn func(map[string]any) (string, map[string]any)
}

func (s *stubPerEmployeePolicy) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	src, out := s.fn(input)
	return &runner.Result{
		Output: out,
		Trace:  map[string]any{"source": src, "revision": 1},
	}, nil
}

func (*stubPerEmployeePolicy) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubPerEmployeePolicy) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestRequireSchedulableEmployeeLeavingStatusAndDST(t *testing.T) {
	f := rosterFixture(t)
	f.repo.Seed("Company", map[string]any{"id": tCompany, "tenant_id": tTenant, "timezone": "America/New_York"})
	f.repo.Seed("Employee",
		map[string]any{
			"id": "emp-leaver", "tenant_id": tTenant, "company_id": tCompany,
			"employment_status": "active", "leaving_status": "resigned", "termination_date": "2026-06-03",
			"full_name": "Leaver",
		},
		map[string]any{
			"id": "emp-term", "tenant_id": tTenant, "company_id": tCompany,
			"employment_status": "active", "leaving_status": "terminated",
			"full_name": "No Date Leaver",
		},
	)
	// 2026-06-04T03:00:00Z is 2026-06-03 23:00 EDT (still within the termination day in New York).
	onLastDay := newShiftDoc("sch-draft", "emp-leaver", "2026-06-04T02:00:00Z", "2026-06-04T03:30:00Z")
	if err := f.svc.BeforeShiftCreate(f.ctx, onLastDay); err != nil {
		t.Fatalf("shift on last day in company TZ refused: %v", err)
	}
	// 2026-06-04T04:00:00Z is 2026-06-04 00:00 EDT (past termination date).
	afterLastDay := newShiftDoc("sch-draft", "emp-leaver", "2026-06-04T04:00:00Z", "2026-06-04T12:00:00Z")
	if err := f.svc.BeforeShiftCreate(f.ctx, afterLastDay); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("shift after leaving_status cutoff = %v, want validation error", err)
	}
	noDate := newShiftDoc("sch-draft", "emp-term", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	if err := f.svc.BeforeShiftCreate(f.ctx, noDate); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("terminated without date = %v, want validation error", err)
	}
}
