package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestClockAttendance_OwnEmployeeInAndOut(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		if entity == "Employee" {
			var out []map[string]any
			for _, it := range items {
				if uid, ok := f["user_id"]; !ok || it["user_id"] == uid {
					out = append(out, it)
				}
			}
			return out
		}
		return attendanceListFilter(entity, f, items)
	}
	repo.Seed("Employee", map[string]any{"id": "e-own", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "clock-user"})
	repo.Seed("Employee", map[string]any{"id": "e-other", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "someone-else"})
	svc := newLeaveTestService(repo)

	stranger := testutil.ScopedContext(t, "tenant-test", "company-test", "no-employee-user", "associate")
	if _, err := svc.ClockAttendance(stranger, types.ClockAttendanceRequest{Action: "in"}); err == nil {
		t.Fatal("a user without an employee record clocked in")
	}

	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "clock-user", "associate")
	if _, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "out"}); err == nil {
		t.Fatal("clocked out without clocking in")
	}
	in, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if in.EmployeeID != "e-own" || in.ClockIn == nil || in.ClockOut != nil {
		t.Fatalf("clock in = %+v", in)
	}
	mine, err := svc.GetMyAttendance(ctx, types.MyAttendanceRequest{})
	if err != nil || !mine.ClockedIn {
		t.Fatalf("my attendance = %+v (%v)", mine, err)
	}
	if _, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "in"}); err == nil {
		t.Fatal("clocked in twice the same day")
	}
	// Move the clock-in an hour back so the clock-out is later than it.
	rows, _, _ := repo.List(ctx, "Attendance", map[string]any{"employee_id": "e-own"}, 5, 0)
	earlier := in.ClockIn.Add(-time.Hour)
	if _, err := repo.Update(ctx, "Attendance", rows[0]["id"].(string), map[string]any{"clock_in": earlier}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "out"})
	if err != nil {
		t.Fatal(err)
	}
	if out.ClockOut == nil || out.EmployeeID != "e-own" {
		t.Fatalf("clock out = %+v", out)
	}
}

// A shift still open from yesterday is clocked out, not in again.
func TestClockAttendance_OpenOvernightShiftRefusesClockIn(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		if entity == "Employee" {
			var out []map[string]any
			for _, it := range items {
				if uid, ok := f["user_id"]; !ok || it["user_id"] == uid {
					out = append(out, it)
				}
			}
			return out
		}
		return attendanceListFilter(entity, f, items)
	}
	repo.Seed("Employee", map[string]any{"id": "e-night", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "night-user"})
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	repo.Seed("Attendance", map[string]any{
		"id": "a-night", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e-night",
		"work_date": today.AddDate(0, 0, -1).Format("2006-01-02"), "clock_in": now.Add(-3 * time.Hour), "status": "present",
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "night-user", "associate")

	if _, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "in"}); err == nil {
		t.Fatal("clocked in while yesterday's shift is still open")
	}
	out, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "out"})
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "a-night" || out.ClockOut == nil {
		t.Fatalf("clock out closed %+v, want yesterday's shift", out)
	}
}

func TestMarkManualClock(t *testing.T) {
	in, out := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC)
	stored := &types.Attendance{ClockIn: &in, ClockOut: &out, ClockInSource: types.ClockSourceTill, ClockOutSource: types.ClockSourceTill}
	for name, tc := range map[string]struct {
		data            map[string]any
		stored          *types.Attendance
		inFrom, outFrom any
		touches         bool
	}{
		"a new record HR types":     {data: map[string]any{"clock_in": in, "clock_out": "2026-12-22T17:00:00Z"}, inFrom: "manual", outFrom: "manual"},
		"the same times":            {data: map[string]any{"clock_in": in.Format(time.RFC3339), "clock_out": out}, stored: stored},
		"a corrected clock-out":     {data: map[string]any{"clock_out": out.Add(time.Hour)}, stored: stored, outFrom: "manual"},
		"a removed clock-out":       {data: map[string]any{"clock_out": nil}, stored: stored, outFrom: nil, touches: true},
		"the clock says its source": {data: map[string]any{"clock_in": in, "clock_in_source": "till"}, inFrom: "till"},
		"no clock time":             {data: map[string]any{"status": "late"}, stored: stored},
	} {
		markManualClock(tc.data, tc.stored)
		if tc.data["clock_in_source"] != tc.inFrom || tc.data["clock_out_source"] != tc.outFrom {
			t.Errorf("%s: sources = %v, %v; want %v, %v", name, tc.data["clock_in_source"], tc.data["clock_out_source"], tc.inFrom, tc.outFrom)
		}
		if _, set := tc.data["clock_out_source"]; tc.touches && !set {
			t.Errorf("%s: the source is left standing", name)
		}
	}
}
