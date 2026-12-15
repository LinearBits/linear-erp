package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A scheduler who may not read leave requests is not told who is on leave,
// and is told that leave was not checked.
func TestRoster_LeaveIsReadOnlyByThoseWhoMaySeeIt(t *testing.T) {
	f := rosterFixture(t)
	f.seedShift("on-leave", "sch-draft", "emp-3", "draft", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	f.repo.Seed("Shift", map[string]any{"id": "open", "tenant_id": tTenant, "company_id": tCompany, "schedule_id": "sch-draft",
		"employee_id": "emp-1", "status": "draft", "shift_start": "2026-06-05T09:00:00Z", "shift_end": "2026-06-05T17:00:00Z"})

	seen, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil || !seen.LeaveChecked || breachKeys(seen.Violations) != "emp-3:leave@2026-06-04" {
		t.Fatalf("with leave visible = %+v, %v", seen, err)
	}

	// Leave requests are read under their own grant or the employee one.
	f.access.denied["leaverequest"] = true
	f.access.denied["employee"] = true
	hidden, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil || hidden.LeaveChecked || len(hidden.Violations) != 0 {
		t.Fatalf("with leave hidden = %+v, %v; want no leave breach and leave_checked false", hidden, err)
	}
	cover, err := f.svc.FindShiftCover(f.ctx, CoverRequest{ShiftID: "open"})
	if err != nil || cover.LeaveChecked {
		t.Fatalf("cover with leave hidden = %+v, %v", cover, err)
	}
	for _, c := range cover.Candidates {
		if c.OnLeave {
			t.Fatalf("%s is shown as on leave to a caller who may not read leave", c.EmployeeID)
		}
	}
}

// The staff directory grant (employee:view) does not show colleagues' leave:
// only leave's own grant, HR editing or deciding leave does.
func TestRoster_StaffDirectoryAloneDoesNotShowLeave(t *testing.T) {
	f := rosterFixture(t)
	f.seedShift("on-leave", "sch-draft", "emp-3", "draft", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	f.access.denied["leaverequest"] = true
	f.access.denied["employee:edit"] = true
	staff, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil || staff.LeaveChecked || len(staff.Violations) != 0 {
		t.Fatalf("employee:view only = %+v, %v; want leave unread", staff, err)
	}

	delete(f.access.denied, "employee:edit")
	hr, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if err != nil || !hr.LeaveChecked || breachKeys(hr.Violations) != "emp-3:leave@2026-06-04" {
		t.Fatalf("employee:edit = %+v, %v; want leave read", hr, err)
	}
}

func TestRoster_IsNotForRolesLimitedToTheirOwnRecords(t *testing.T) {
	f := rosterFixture(t)
	f.access.scope = "own"
	_, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft"})
	if apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("check: err = %v, want forbidden", err)
	}
	_, err = f.svc.FindShiftCover(f.ctx, CoverRequest{ScheduleID: "sch-draft", ShiftStart: "2026-06-04T09:00:00Z", ShiftEnd: "2026-06-04T17:00:00Z"})
	if apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("cover: err = %v, want forbidden", err)
	}
}

// A caller with no company selected reads the schedule's company, not every
// company of the tenant.
func TestRoster_ReadsTheSchedulesCompany(t *testing.T) {
	f := rosterFixture(t)
	// Another company's employee works a double shift that day, and another
	// company's shift is filed under emp-2.
	f.repo.Seed("Shift",
		map[string]any{"id": "elsewhere", "tenant_id": tTenant, "company_id": "c2", "schedule_id": "sch-c2",
			"employee_id": "emp-2", "status": "published", "shift_start": "2026-06-04T00:00:00Z", "shift_end": "2026-06-04T08:30:00Z"})
	tenantWide := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tTenant, UserID: "u9"})

	cover, err := f.svc.FindShiftCover(tenantWide, CoverRequest{
		ScheduleID: "sch-draft", ShiftStart: "2026-06-04T09:00:00Z", ShiftEnd: "2026-06-04T17:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cover.Candidates {
		if c.EmployeeID == "emp-other" {
			t.Fatal("another company's employee is offered as cover")
		}
		if c.EmployeeID == "emp-2" && (len(c.Breaches) != 0 || c.WeekHoursBefore != 0) {
			t.Fatalf("emp-2 is judged on another company's shift: %+v", c)
		}
	}
	if cover.Considered != 3 {
		t.Fatalf("considered %d employees, want the three of the schedule's company", cover.Considered)
	}
}

// With ten days in a row allowed, a run that began nine days before the
// schedule has to be read from its start to be counted.
func TestRoster_LooksBackAsFarAsTheRunOfDaysAllowed(t *testing.T) {
	f := rosterFixture(t)
	// emp-2 works every day from 23 May to 2 June: eleven days.
	for day := 0; day < 11; day++ {
		date := fixedNow.AddDate(0, 0, -11+day) // 23 May + day
		schedule := "sch-pub"
		if date.Month() == 6 {
			schedule = "sch-draft"
		}
		start := date.Format("2006-01-02")
		f.seedShift(fmt.Sprintf("run-%02d", day), schedule, "emp-2", "published", start+"T09:00:00Z", start+"T15:00:00Z")
	}
	rules := &RulesInput{MaxConsecutiveDays: intp(10)}
	got, err := f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft", Rules: rules})
	if err != nil {
		t.Fatal(err)
	}
	if keys := breachKeys(got.Violations); !strings.Contains(keys, "emp-2:consecutive_days@") {
		t.Fatalf("violations = %q, want the eleventh day in a row flagged", keys)
	}
	// Ten in a row is allowed: one day fewer and nothing is wrong.
	f.repo.Seed("Shift", map[string]any{"id": "run-00", "tenant_id": tTenant, "company_id": tCompany, "schedule_id": "sch-pub",
		"employee_id": "emp-2", "status": "cancelled", "shift_start": "2026-05-23T09:00:00Z", "shift_end": "2026-05-23T15:00:00Z"})
	got, err = f.svc.CheckSchedule(f.ctx, RosterCheckRequest{ID: "sch-draft", Rules: rules})
	if err != nil || strings.Contains(breachKeys(got.Violations), "consecutive_days") {
		t.Fatalf("ten days in a row = %q, %v; want no breach", breachKeys(got.Violations), err)
	}
}
