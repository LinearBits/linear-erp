package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestValidateAttendanceTimes(t *testing.T) {
	wd := time.Date(2024, 8, 2, 0, 0, 0, 0, time.UTC)
	in := time.Date(2024, 8, 2, 9, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		in, out time.Time
		ok      bool
	}{
		"normal":          {in, in.Add(8 * time.Hour), true},
		"overnight":       {in.Add(13 * time.Hour), in.Add(21 * time.Hour), true},
		"out before in":   {in, in.Add(-time.Hour), false},
		"zero length":     {in, in, false},
		"over 24h":        {in, in.Add(25 * time.Hour), false},
		"far from worked": {in.AddDate(0, 0, 5), in.AddDate(0, 0, 5).Add(time.Hour), false},
	} {
		inT, outT := c.in, c.out
		if err := validateAttendanceTimes(wd, &inT, &outT); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	if err := attendanceTimesHook(context.Background(), map[string]any{
		"work_date": "2024-08-02", "clock_in": "2024-08-02T17:00:00Z", "clock_out": "2024-08-02T09:00:00Z",
	}); err == nil {
		t.Fatal("generic attendance write accepted clock_out before clock_in")
	}
	for _, clockIn := range []any{nil, "", 123, false, &time.Time{}} {
		doc := map[string]any{"work_date": "2024-08-02", "clock_in": clockIn, "clock_out": "2024-08-02T17:00:00Z"}
		if err := attendanceTimesHook(context.Background(), doc); err == nil {
			t.Errorf("generic attendance write accepted a checkout with invalid check-in %#v", clockIn)
		}
	}
	// Clearing a clock time in the form sends "": it is stored as no time.
	cleared := map[string]any{"work_date": "2024-08-02", "clock_in": "2024-08-02T09:00:00Z", "clock_out": " "}
	if err := attendanceTimesHook(context.Background(), cleared); err != nil {
		t.Fatal(err)
	}
	if v, ok := cleared["clock_out"]; !ok || v != nil {
		t.Fatalf("cleared clock_out = %#v, want nil", v)
	}
}

func TestRecordAttendance_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = attendanceListFilter
	repo.Seed("Employee", map[string]any{
		"id": "emp-2", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := hrSvcWithRepo(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", Role: "manager",
	})
	clockIn := time.Date(2024, 8, 2, 9, 0, 0, 0, time.UTC)
	out, err := svc.recordAttendance(ctx, types.RecordAttendance{
		EmployeeID: "emp-2",
		WorkDate:   clockIn,
		ClockIn:    &clockIn,
		Status:     "present",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.EmployeeID != "emp-2" {
		t.Fatalf("out=%+v", out)
	}
}

func TestNormalizeAttendanceStatus(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"", "present", true},
		{" Late ", "late", true},
		{"half_day", "half_day", true},
		{"on_leave", "on_leave", true},
		{"complete", "", false},
	}
	for _, tc := range cases {
		got, err := normalizeAttendanceStatus(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Fatalf("normalizeAttendanceStatus(%q) = %q, %v", tc.in, got, err)
		}
	}
}

func TestAttendanceWriteHook_EmployeeMustBeInTheCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "mine", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("Employee", map[string]any{"id": "other", "tenant_id": "tenant-test", "company_id": "company-other"})
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)
	if err := svc.attendanceWriteHook(ctx, map[string]any{"employee_id": "mine", "work_date": "2030-03-03"}); err != nil {
		t.Fatalf("own company: %v", err)
	}
	if err := svc.attendanceWriteHook(ctx, map[string]any{"employee_id": "other", "work_date": "2030-03-03"}); err == nil {
		t.Fatal("attendance recorded for another company's employee")
	}
	if err := svc.attendanceWriteHook(ctx, map[string]any{"employee_id": "mine", "work_date": "2030-03-03", "status": "vacation"}); err == nil {
		t.Fatal("unknown status accepted")
	}
	if err := svc.attendanceWriteHook(ctx, map[string]any{"employee_id": "mine", "work_date": "2030-03-03", "hours": 8}); err == nil {
		t.Fatal("a save must not invent hours")
	}
	in := time.Date(2030, 3, 3, 9, 0, 0, 0, time.UTC)
	out := in.Add(8 * time.Hour)
	paid := types.Attendance{Status: "present", ClockIn: &in, ClockOut: &out}
	if !attendanceShiftPays(paid) {
		t.Fatal("a present shift should count")
	}
	paid.Status = "absent"
	if attendanceShiftPays(paid) {
		t.Fatal("an absent day must not invent hours")
	}
	paid.Status = "on_leave"
	if attendanceShiftPays(paid) {
		t.Fatal("an on-leave day must not invent hours")
	}
}
