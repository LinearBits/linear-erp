package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type spyingCRUD struct {
	plugincaps.CRUDPort
	listedFilters map[string][]map[string]any
}

func (s *spyingCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	cp := make(map[string]any, len(filters))
	for k, v := range filters {
		cp[k] = v
	}
	s.listedFilters[entity] = append(s.listedFilters[entity], cp)
	return s.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestEmployeeNamesRequestsPolicyFields(t *testing.T) {
	f := rosterFixture(t)
	spy := &spyingCRUD{
		CRUDPort:      f.svc.deps.CRUD,
		listedFilters: map[string][]map[string]any{},
	}
	if _, _, err := employeeNames(f.ctx, spy, rosterScope{tenantID: tTenant, companyID: tCompany}); err != nil {
		t.Fatalf("employeeNames: %v", err)
	}
	empFilters := spy.listedFilters["Employee"]
	if len(empFilters) == 0 {
		t.Fatal("expected Employee List query")
	}
	fields, _ := empFilters[0]["__fields"].([]string)
	for _, want := range []string{"job_title", "employment_type", "leaving_status", "termination_date", "archived"} {
		if !slices.Contains(fields, want) {
			t.Fatalf("__fields %v missing %q", fields, want)
		}
	}
}

func TestFindShiftCover_ExcludesLeaversAndReloadsWideNightShiftMargin(t *testing.T) {
	exec := &stubRosterPolicyRunner{fn: func(in map[string]any) map[string]any {
		if night, _ := in["is_night_shift"].(bool); night {
			return map[string]any{
				"min_rest_hours": 16.0, "max_daily_hours": 12.0, "max_weekly_hours": 48.0, "max_consecutive_days": 6.0,
			}
		}
		return map[string]any{
			"min_rest_hours": 11.0, "max_daily_hours": 12.0, "max_weekly_hours": 48.0, "max_consecutive_days": 6.0,
		}
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	f := newFixture(t)
	f.repo.Seed("Employee",
		map[string]any{
			"id": "emp-resigned", "tenant_id": tTenant, "company_id": tCompany,
			"employment_status": "active", "leaving_status": "resigned", "termination_date": "2026-06-03",
			"full_name": "Resigned Person",
		},
		map[string]any{
			"id": "emp-night", "tenant_id": tTenant, "company_id": tCompany,
			"employment_status": "active", "full_name": "Night Cover",
		},
	)
	// Existing night shift on emp-night inside the schedule/margin means MinRestHours rises from 11 to 16.
	f.seedShift("night-prev", "sch-draft", "emp-night", "draft", "2026-06-03T22:00:00Z", "2026-06-04T06:00:00Z")
	// Slot on 2026-06-04 at 20:00 (14h rest after 06:00: passes 11h day policy, fails 16h night policy).
	got, err := f.svc.FindShiftCover(f.ctx, CoverRequest{
		ScheduleID: "sch-draft",
		ShiftStart: time.Date(2026, 6, 4, 20, 0, 0, 0, time.UTC).Format(time.RFC3339),
		ShiftEnd:   time.Date(2026, 6, 4, 22, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Role:       "Cashier",
	})
	if err != nil {
		t.Fatalf("FindShiftCover: %v", err)
	}
	for _, c := range got.Candidates {
		if c.EmployeeID == "emp-resigned" {
			t.Fatal("leaver past termination_date via leaving_status was still offered as cover")
		}
	}
	night := candidateFromNamed(t, got.Candidates, "emp-night")
	if night.Eligible || len(night.Breaches) == 0 || night.Breaches[0].Rule != RuleRest {
		t.Fatalf("expected rest breach under 16h night policy, got %+v", night)
	}
}
