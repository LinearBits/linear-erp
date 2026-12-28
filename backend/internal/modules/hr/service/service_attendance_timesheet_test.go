package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// equalityListFilter matches plain equality filters and ignores range
// operators and list hints (__full_row, include_archived) (the sync re-checks timesheet periods itself).
func equalityListFilter(entity string, filters map[string]any, items []map[string]any) []map[string]any {
	if entity == "Attendance" {
		return attendanceListFilter(entity, filters, items)
	}
	var out []map[string]any
	for _, it := range items {
		ok := true
		for k, v := range filters {
			if _, isMap := v.(map[string]any); isMap || strings.HasPrefix(k, "__") || k == "include_archived" {
				continue
			}
			if crud.Stringify(it[k]) != crud.Stringify(v) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func attendanceTimesheetFixture(t *testing.T) (*testutil.MockEntityRepository, *DefaultService, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Employee", map[string]any{"id": "emp-h", "tenant_id": "tenant-test", "company_id": "company-test"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", Role: "manager"})
	return repo, hrSvcWithRepo(repo), ctx
}

func clockTimes(day time.Time, fromHour, toHour int) (*time.Time, *time.Time) {
	in := day.Add(time.Duration(fromHour) * time.Hour)
	out := day.Add(time.Duration(toHour) * time.Hour)
	return &in, &out
}

func TestAttendanceRejectsOverlappingShiftAcrossWorkDates(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	start, end := clockTimes(day, 22, 30)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: start, ClockOut: end}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Attendance().Create(ctx, map[string]any{
		"employee_id": "emp-h", "work_date": "2026-09-15",
		"clock_in": "2026-09-15T05:00:00Z", "clock_out": "2026-09-15T09:00:00Z",
	})
	if err == nil {
		t.Fatal("recorded overlapping attendance on adjacent days")
	}
	if rows := entriesFor(t, repo, ctx); len(rows) != 1 {
		t.Fatalf("overlapping attendance wrote timesheet entries: %v", rows)
	}
	_, err = svc.Attendance().Create(ctx, map[string]any{
		"employee_id": "emp-h", "work_date": "2026-09-15",
		"clock_in": "2026-09-15T06:00:00Z", "clock_out": "2026-09-15T09:00:00Z",
	})
	if err != nil {
		t.Fatalf("attendance starting as the earlier shift ends: %v", err)
	}
}

func TestAttendanceWorkDateUsesTheCompanyTimezone(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Africa/Cairo"})
	data := map[string]any{"employee_id": "emp-h", "work_date": "2026-09-14", "clock_in": "2026-09-14T22:00:00Z"}
	if _, err := svc.Attendance().Create(ctx, data); err == nil {
		t.Fatal("a check in on September 15 in Cairo was allocated to September 14")
	}
	data["work_date"] = "2026-09-15"
	if _, err := svc.Attendance().Create(ctx, data); err != nil {
		t.Fatalf("check in on the company work date: %v", err)
	}
}

func TestExpiredAttendanceDoesNotAppearClockedIn(t *testing.T) {
	now := time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC)
	start := now.Add(-25 * time.Hour)
	att := &types.Attendance{ClockIn: &start}
	if openAttendanceAt(att, now) {
		t.Fatal("a missed clock out from over 24 hours ago was treated as an active shift")
	}
	start = now.Add(-time.Hour)
	if !openAttendanceAt(att, now) {
		t.Fatal("a running shift was treated as closed")
	}
}

func entriesFor(t *testing.T, repo *testutil.MockEntityRepository, ctx context.Context) []map[string]any {
	t.Helper()
	rows, _, err := repo.List(ctx, "TimesheetEntry", map[string]any{"employee_id": "emp-h"}, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestRecordAttendance_UpsertsTimesheetEntryIdempotently(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)

	in, out := clockTimes(day, 9, 17)
	for i := 0; i < 2; i++ {
		if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
			t.Fatal(err)
		}
	}
	sheets, _, _ := repo.List(ctx, "Timesheet", map[string]any{"employee_id": "emp-h"}, 100, 0)
	if len(sheets) != 1 {
		t.Fatalf("timesheets = %d, want 1 draft", len(sheets))
	}
	if sheets[0]["status"] != "draft" || sheets[0]["period_start"] != "2026-09-01" || sheets[0]["period_end"] != "2026-09-30" {
		t.Fatalf("draft timesheet = %v", sheets[0])
	}
	entries := entriesFor(t, repo, ctx)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if h, _ := conv.AsFloat64(entries[0]["hours"]); h != 8 {
		t.Fatalf("hours = %v, want 8", h)
	}

	// A corrected clock-out updates the same entry.
	in, out = clockTimes(day, 9, 18)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
		t.Fatal(err)
	}
	entries = entriesFor(t, repo, ctx)
	if h, _ := conv.AsFloat64(entries[0]["hours"]); len(entries) != 1 || h != 9 {
		t.Fatalf("after correction: %d entries, hours %v", len(entries), h)
	}

	// Removing the clock-out voids the entry.
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in}); err != nil {
		t.Fatal(err)
	}
	entries = entriesFor(t, repo, ctx)
	if len(entries) != 1 || entries[0]["status"] != "voided" || payrollCountsEntry(entries[0]) {
		t.Fatalf("open attendance left a counted entry: %v", entries)
	}
}

func TestEarlierAttendanceCorrectionPreservesOtherShift(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	record := func(from, to int) string {
		t.Helper()
		in, out := clockTimes(day, from, to)
		row, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	morning, afternoon := record(8, 12), record(13, 17)
	firstCorrection := record(8, 11)
	secondCorrection := record(8, 11)
	if firstCorrection != morning || secondCorrection != morning {
		t.Fatal("a correction of the first shift must retain its attendance ID")
	}
	if _, err := svc.Attendance().Create(ctx, map[string]any{"employee_id": "emp-h", "work_date": day.Format(dateLayout), "status": "absent"}); err == nil {
		t.Fatal("added a whole-day absence over clocked shifts")
	}
	if err := svc.Attendance().Delete(ctx, morning); err != nil {
		t.Fatal(err)
	}
	entries := entriesFor(t, repo, ctx)
	if len(entries) != 2 {
		t.Fatalf("expected two entries after retry, got %v", entries)
	}
	for _, e := range entries {
		if e["attendance_id"] == afternoon {
			if hours, _ := conv.AsFloat64(e["hours"]); !payrollCountsEntry(e) || hours != 4 {
				t.Fatalf("afternoon shift changed: %v", e)
			}
		} else if payrollCountsEntry(e) {
			t.Fatalf("removed shift still counted: %v", e)
		}
	}
}

func TestRecordAttendance_UsesExistingDraftAndSkipsLockedTimesheets(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-draft", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h",
		"period_start": "2026-09-01", "period_end": "2026-09-15", "status": "draft",
	})
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-sub", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h",
		"period_start": "2026-09-16", "period_end": "2026-09-30", "status": "submitted",
	})

	day := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	in, out := clockTimes(day, 8, 12)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
		t.Fatal(err)
	}
	locked := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	in, out = clockTimes(locked, 8, 12)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: locked, ClockIn: in, ClockOut: out}); err != nil {
		t.Fatal(err)
	}

	sheets, _, _ := repo.List(ctx, "Timesheet", map[string]any{"employee_id": "emp-h"}, 100, 0)
	if len(sheets) != 2 {
		t.Fatalf("a new timesheet was created: %v", sheets)
	}
	entries := entriesFor(t, repo, ctx)
	if len(entries) != 1 || crud.Stringify(entries[0]["work_date"]) != "2026-09-10" {
		t.Fatalf("entries = %v, want only the 10 Sep entry (20 Sep is in a submitted timesheet)", entries)
	}
}

func TestAttendanceGenericCreate_SyncsTimesheet(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	if _, err := svc.Attendance().Create(ctx, map[string]any{
		"id": "att-g", "employee_id": "emp-h", "work_date": "2026-09-14",
		"clock_in": "2026-09-14T09:00:00Z", "clock_out": "2026-09-14T13:30:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	entries := entriesFor(t, repo, ctx)
	if h, _ := conv.AsFloat64(entries[0]["hours"]); len(entries) != 1 || h != 4.5 || entries[0]["source"] != "attendance" || entries[0]["timesheet_id"] == nil {
		t.Fatalf("entries = %v", entries)
	}
}

func TestAttendanceDelete_VoidsTimesheetEntry(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	if _, err := svc.Attendance().Create(ctx, map[string]any{
		"id": "att-d", "employee_id": "emp-h", "work_date": "2026-09-14",
		"clock_in": "2026-09-14T09:00:00Z", "clock_out": "2026-09-14T17:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Attendance().Delete(ctx, "att-d"); err != nil {
		t.Fatal(err)
	}
	entries := entriesFor(t, repo, ctx)
	if len(entries) != 1 || payrollCountsEntry(entries[0]) {
		t.Fatalf("deleted attendance left a counted timesheet entry: %v", entries)
	}
}

func TestAttendanceMovedToAnotherDay_VoidsOldEntry(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	if _, err := svc.Attendance().Create(ctx, map[string]any{
		"id": "att-m", "employee_id": "emp-h", "work_date": "2026-09-14",
		"clock_in": "2026-09-14T09:00:00Z", "clock_out": "2026-09-14T17:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Attendance().Update(ctx, "att-m", map[string]any{
		"work_date": "2026-09-15", "clock_in": "2026-09-15T09:00:00Z", "clock_out": "2026-09-15T17:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	counted := map[string]float64{}
	for _, e := range entriesFor(t, repo, ctx) {
		if payrollCountsEntry(e) {
			h, _ := conv.AsFloat64(e["hours"])
			counted[crud.Stringify(e["work_date"])] += h
		}
	}
	if len(counted) != 1 || counted["2026-09-15"] != 8 {
		t.Fatalf("counted hours by day = %v, want only 8h on 2026-09-15", counted)
	}
}

func TestDraftTimesheetPeriod_AvoidsOtherTimesheets(t *testing.T) {
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	from, to := draftTimesheetPeriod(day, monthStart(day), monthEnd(day), []map[string]any{
		{"period_start": "2026-08-25", "period_end": "2026-09-07"},
		{"period_start": "2026-09-21", "period_end": "2026-10-04"},
	})
	if from.Format("2006-01-02") != "2026-09-08" || to.Format("2006-01-02") != "2026-09-20" {
		t.Fatalf("period = %s..%s, want 2026-09-08..2026-09-20", from.Format("2006-01-02"), to.Format("2006-01-02"))
	}
}

func TestRecordAttendance_DraftTimesheetFollowsCompanyPayPeriod(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test",
		"settings": map[string]any{"pay_frequency": "semi_monthly"}})
	for _, d := range []int{14, 16} {
		day := time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC)
		in, out := clockTimes(day, 9, 17)
		if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
			t.Fatal(err)
		}
	}
	sheets, _, _ := repo.List(ctx, "Timesheet", map[string]any{"employee_id": "emp-h"}, 100, 0)
	periods := map[string]string{}
	for _, ts := range sheets {
		periods[crud.Stringify(ts["period_start"])] = crud.Stringify(ts["period_end"])
	}
	if len(periods) != 2 || periods["2026-09-01"] != "2026-09-15" || periods["2026-09-16"] != "2026-09-30" {
		t.Fatalf("draft timesheet periods = %v, want 1–15 and 16–30 September", periods)
	}
}

// An approved timesheet locks its days even when an overlapping draft also
// covers them.
func TestRecordAttendance_OverlappingDraftDoesNotUnlockApprovedDay(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-draft", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h",
		"period_start": "2026-09-01", "period_end": "2026-09-30", "status": "draft",
	})
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-approved", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h",
		"period_start": "2026-09-01", "period_end": "2026-09-15", "status": "approved",
	})
	day := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	in, out := clockTimes(day, 8, 12)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
		t.Fatal(err)
	}
	if entries := entriesFor(t, repo, ctx); len(entries) != 0 {
		t.Fatalf("entries = %v, want none (10 Sep is in an approved timesheet)", entries)
	}
}

// payrollCountsEntry mirrors payroll's rule for the entries it pays: not
// voided, not archived.
func payrollCountsEntry(entry map[string]any) bool {
	if mapBool(entry, "voided") || mapBool(entry, "archived") {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(mapString(entry, "status")), "voided")
}

// The timesheet attendance opens is the employee's: the HR member who keyed
// in the day is not its author, so they can still approve it.
func TestRecordAttendance_OpenedTimesheetIsTheEmployees(t *testing.T) {
	repo, svc, _ := attendanceTimesheetFixture(t)
	repo.Seed("Employee", map[string]any{"id": "emp-u", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "staff-user"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "hr-user", Role: "manager"})
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	in, out := clockTimes(day, 9, 17)
	for _, emp := range []string{"emp-u", "emp-h"} {
		if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: emp, WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
			t.Fatal(err)
		}
	}
	for emp, want := range map[string]string{"emp-u": "staff-user", "emp-h": attendanceTimesheetCreator} {
		sheets, _, _ := repo.List(ctx, "Timesheet", map[string]any{"employee_id": emp}, 10, 0)
		if len(sheets) != 1 || sheets[0]["created_by_id"] != want {
			t.Fatalf("%s timesheets = %v, want one entered by %s", emp, sheets, want)
		}
	}
}

// A record saved on a day whose timesheet was sent or approved names that
// timesheet while the hours differ, and its hours cannot be deleted from under
// it; once the timesheet takes entries again it is brought up to date.
func TestAttendanceOnLockedTimesheet_IsMarkedAndSyncedLater(t *testing.T) {
	repo, svc, ctx := attendanceTimesheetFixture(t)
	created, err := svc.Attendance().Create(ctx, map[string]any{
		"id": "att-l", "employee_id": "emp-h", "work_date": "2026-09-14",
		"clock_in": "2026-09-14T09:00:00Z", "clock_out": "2026-09-14T17:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created["timesheet_locked_id"] != nil {
		t.Fatalf("an open timesheet took the hours: %v", created)
	}
	sheet := crud.Stringify(entriesFor(t, repo, ctx)[0]["timesheet_id"])
	setSheet := func(status string) {
		t.Helper()
		if _, err := repo.Update(ctx, "Timesheet", sheet, map[string]any{"status": status}); err != nil {
			t.Fatal(err)
		}
	}
	mark := func(patch map[string]any) any {
		t.Helper()
		if _, err := svc.Attendance().Update(ctx, "att-l", patch); err != nil {
			t.Fatal(err)
		}
		row, err := repo.Get(ctx, "Attendance", "att-l")
		if err != nil {
			t.Fatal(err)
		}
		return row["timesheet_locked_id"]
	}
	setSheet("approved")
	if got := mark(map[string]any{"notes": "checked"}); got != nil {
		t.Fatalf("marked although the hours agree: %v", got)
	}
	if got := mark(map[string]any{"clock_out": "2026-09-14T18:00:00Z"}); got != sheet {
		t.Fatalf("mark = %v, want %s", got, sheet)
	}
	if got := mark(map[string]any{"clock_out": "2026-09-14T17:00:00Z"}); got != nil {
		t.Fatalf("mark stayed after the hours agreed again: %v", got)
	}
	if err := svc.Attendance().Delete(ctx, "att-l"); !apperr.IsConflict(err) {
		t.Fatalf("deleted under an approved timesheet: %v", err)
	}
	// Marked absent, the day still differs from the timesheet that pays it.
	if got := mark(map[string]any{"status": "absent", "clock_in": nil, "clock_out": nil}); got != sheet {
		t.Fatalf("mark = %v, want %s", got, sheet)
	}
	setSheet("draft")
	told := recordAnnouncements(t)
	if err := svc.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return svc.SyncTimesheetAttendance(txCtx, sheet)
	}); err != nil {
		t.Fatal(err)
	}
	if row := told.want(t, "Attendance", "updated"); row["employee_id"] != "emp-h" || row["timesheet_locked_id"] != nil {
		t.Fatalf("the workflows read %v", row)
	}
	entries := entriesFor(t, repo, ctx)
	if len(entries) != 1 || payrollCountsEntry(entries[0]) {
		t.Fatalf("the reopened timesheet still pays the absent day: %v", entries)
	}
	if row, _ := repo.Get(ctx, "Attendance", "att-l"); row["timesheet_locked_id"] != nil {
		t.Fatalf("mark stayed after the timesheet took the change: %v", row)
	}
}
