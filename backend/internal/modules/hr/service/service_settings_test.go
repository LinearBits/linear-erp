package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func clockedHRService(repo *testutil.MockEntityRepository, now time.Time) *DefaultService {
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: r, TxMgr: testTxManager{}, Clock: pluginkit.FixedClock{Fixed: now},
	})).(*DefaultService)
}

func saveHRSetting(t *testing.T, repo *testutil.MockEntityRepository, values map[string]any) {
	t.Helper()
	if err := hrsettings.Save(testutil.AdminContext(t), crud.NewCRUDPort(repo), "tenant-test", "company-test", values); err != nil {
		t.Fatal(err)
	}
}

func TestGetHRSettings_FreshCompanyShowsTheServerDefaults(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	svc := clockedHRService(repo, time.Now())
	got, err := svc.GetHRSettings(testutil.AdminContext(t), types.GetHRSettingsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.WeekendDays) != 2 || got.WeekendDays[0] != "friday" || got.WeekendDays[1] != "saturday" ||
		got.PayFrequency != "monthly" || got.LeaveManagerHours != 48 || got.EmployeeNumberAuto ||
		got.UnpaidLeaveDayBasis != hrsettings.DayBasisWorkingDays || got.OvertimeMultiplier != 1.5 || !got.CanEdit {
		t.Fatalf("settings = %+v", got)
	}
}

func TestUpdateHRSettings_SavesTheWorkWeekAndTheRest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	ctx := testutil.AdminContext(t)
	if _, err := repo.Update(ctx, "Company", "company-test", map[string]any{"status": "active", "settings": map[string]any{"invoice_note": "keep me"}}); err != nil {
		t.Fatal(err)
	}
	svc, told := clockedHRService(repo, time.Now()), recordAnnouncements(t)
	weekend := []string{"Saturday", "sunday"}
	weekly, anchor, hours, start := "weekly", "2026-01-05", 12, "09:00"
	got, err := svc.UpdateHRSettings(ctx, types.UpdateHRSettingsRequest{
		WeekendDays: &weekend, PayFrequency: &weekly, PayPeriodAnchor: &anchor,
		LeaveManagerHours: &hours, WorkdayStart: &start,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.WeekendDays) != 2 || got.WeekendDays[0] != "sunday" || got.PayFrequency != "weekly" ||
		got.PayPeriodAnchor != anchor || got.LeaveManagerHours != 12 || got.WorkdayStart != "09:00" {
		t.Fatalf("saved = %+v", got)
	}
	company, _ := repo.Get(ctx, "Company", "company-test")
	settings, _ := settingsMap(company["settings"])
	if settings["invoice_note"] != "keep me" {
		t.Fatalf("company settings lost a key: %v", settings)
	}
	// The status of the company did not move.
	if row := told.want(t, "Company", "updated"); row["currency"] != "EGP" || row["status"] != "active" {
		t.Fatalf("the workflows read %v", row)
	}
	cal, err := svc.companyCalendar(ctx, "tenant-test", "company-test", day(2026, 1, 1), day(2026, 1, 1))
	if err != nil || !cal.weekend[time.Sunday] || cal.weekend[time.Friday] {
		t.Fatalf("work calendar weekend = %v (%v)", cal.weekend, err)
	}

	// Nothing is saved when one value is bad.
	allDays := []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
	if _, err := svc.UpdateHRSettings(ctx, types.UpdateHRSettingsRequest{WeekendDays: &allDays}); err == nil {
		t.Fatal("a week without a working day was saved")
	}
	bad, more := 0, 24
	if _, err := svc.UpdateHRSettings(ctx, types.UpdateHRSettingsRequest{LeaveManagerHours: &more, PayDay: &bad, LateGraceMinutes: ptr(-5)}); err == nil {
		t.Fatal("a negative grace period was saved")
	}
	after, _ := svc.GetHRSettings(ctx, types.GetHRSettingsRequest{})
	if after.LeaveManagerHours != 12 {
		t.Fatalf("a refused save changed the manager time limit to %d", after.LeaveManagerHours)
	}
}

func ptr[T any](v T) *T { return &v }

func cairoCompany(t *testing.T, repo *testutil.MockEntityRepository) {
	t.Helper()
	if _, err := repo.Update(testutil.AdminContext(t), "Company", "company-test", map[string]any{"timezone": "Africa/Cairo"}); err != nil {
		t.Fatal(err)
	}
}

func clockRepo(t *testing.T) *testutil.MockEntityRepository {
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
		if entity == "SystemSetting" {
			var out []map[string]any
			for _, it := range items {
				if it["category"] == f["category"] {
					out = append(out, it)
				}
			}
			return out
		}
		return attendanceListFilter(entity, f, items)
	}
	repo.Seed("Employee", map[string]any{"id": "e-own", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "clock-user"})
	cairoCompany(t, repo)
	return repo
}

// 23:30 UTC on 9 October is 02:30 on 10 October in Cairo (UTC+3): the work date is
// the company's day, not the server's.
func TestClockAttendance_DatesTheCompanyDayNotUTC(t *testing.T) {
	repo := clockRepo(t)
	now := time.Date(2026, 10, 9, 23, 30, 0, 0, time.UTC)
	svc := clockedHRService(repo, now)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "clock-user", "associate")
	in, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if got := in.WorkDate.Format(time.DateOnly); got != "2026-10-10" {
		t.Fatalf("work date = %s, want the Cairo day 2026-10-10", got)
	}
	if in.Status != "present" {
		t.Fatalf("status = %q with no working-day start set", in.Status)
	}
	mine, err := svc.GetMyAttendance(ctx, types.MyAttendanceRequest{})
	if err != nil || !mine.ClockedIn {
		t.Fatalf("my attendance = %+v (%v)", mine, err)
	}
}

func TestClockAttendance_LateAfterTheStartPlusGrace(t *testing.T) {
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		// Cairo is on summer time (UTC+3) in October 2026.
		{time.Date(2026, 10, 10, 6, 10, 0, 0, time.UTC), "present"}, // 09:10 Cairo
		{time.Date(2026, 10, 10, 6, 16, 0, 0, time.UTC), "late"},    // 09:16 Cairo
	} {
		repo := clockRepo(t)
		saveHRSetting(t, repo, map[string]any{hrsettings.KeyWorkdayStart: "09:00", hrsettings.KeyLateGraceMinutes: 15})
		svc := clockedHRService(repo, tc.at)
		ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "clock-user", "associate")
		in, err := svc.ClockAttendance(ctx, types.ClockAttendanceRequest{Action: "in"})
		if err != nil {
			t.Fatal(err)
		}
		if in.Status != tc.want {
			t.Errorf("clock-in at %s UTC: status %q, want %q", tc.at.Format("15:04"), in.Status, tc.want)
		}
	}
}

func TestLeaveChain_ManagerTimeLimitIsTheCompanySetting(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	repo.Seed("Employee", map[string]any{"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "manager-user"})
	if _, err := repo.Update(ctx, "Employee", "e1", map[string]any{"manager_id": "m1"}); err != nil {
		t.Fatal(err)
	}
	saveHRSetting(t, repo, map[string]any{hrsettings.KeyLeaveManagerHours: 12})
	testRoleAssignments = [][2]string{{"manager-user", "manager"}}
	t.Cleanup(func() { testRoleAssignments = nil })
	svc := newLeaveTestService(repo)
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 3)})
	if err != nil {
		t.Fatal(err)
	}
	requests := leaveChainRequests(t, repo, got.ID)
	if stage := approvalchain.SnapshotOf(requests[0]).Stages[0]; stage.SLAHours != 12 {
		t.Fatalf("manager stage SLA = %d, want the saved 12", stage.SLAHours)
	}
}

func TestFillEmployeeNumber_NextFreeNumberWhenAutomatic(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "typed", "tenant_id": "tenant-test", "company_id": "company-test", "employee_number": "EMP-0002"})
	svc := clockedHRService(repo, time.Now())
	ctx := testutil.AdminContext(t)
	var series int64
	restore := nextEmployeeNumber
	nextEmployeeNumber = func(context.Context, *DefaultService, string, string) (int64, error) { series++; return series, nil }
	t.Cleanup(func() { nextEmployeeNumber = restore })

	off := map[string]any{"company_id": "company-test", "tenant_id": "tenant-test"}
	if err := svc.fillEmployeeNumber(ctx, off); err != nil || off["employee_number"] != nil || series != 0 {
		t.Fatalf("numbering off: %v %v", off, err)
	}
	saveHRSetting(t, repo, map[string]any{hrsettings.KeyEmployeeNumberAuto: true})
	first := map[string]any{"company_id": "company-test", "tenant_id": "tenant-test"}
	second := map[string]any{"company_id": "company-test", "tenant_id": "tenant-test"}
	typed := map[string]any{"company_id": "company-test", "tenant_id": "tenant-test", "employee_number": "X-9"}
	for _, data := range []map[string]any{first, second, typed} {
		if err := svc.fillEmployeeNumber(ctx, data); err != nil {
			t.Fatal(err)
		}
	}
	// EMP-0002 was typed by hand earlier: the series skips it.
	if first["employee_number"] != "EMP-0001" || second["employee_number"] != "EMP-0003" || typed["employee_number"] != "X-9" {
		t.Fatalf("numbers = %v, %v, %v", first["employee_number"], second["employee_number"], typed["employee_number"])
	}
}

func TestLeaveCarryOver_UnusedDaysRollIntoTheNextYearUpToTheLimit(t *testing.T) {
	year := time.Now().Year() + 1
	start, end := day(year, 3, 1), day(year, 3, 1)
	repo := leaveFixture(t, "pending", start, end)
	ctx := testutil.AdminContext(t)
	if _, err := repo.Update(ctx, "LeaveType", "annual", map[string]any{"carry_over_max_days": 5.0}); err != nil {
		t.Fatal(err)
	}
	repo.Seed("LeaveBalance", map[string]any{
		"id": "prev", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
		"leave_type_id": "annual", "year": year - 1, "balance": 8.0, "used_days": 13.0,
	})
	svc := newLeaveTestService(repo)
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	want, _ := leaveDaysByYear(start, end, workCalendar{weekend: defaultWeekend})
	rows, _, _ := repo.List(ctx, "LeaveBalance", map[string]any{"year": year}, 10, 0)
	var got map[string]any
	for _, r := range rows {
		if r["year"] == year {
			got = r
		}
	}
	if got == nil || got["balance"] != 21+5-want {
		t.Fatalf("balance row = %v, want 21 + 5 carried - %v", got, want)
	}

	// Without a limit, unused days lapse (today's rule).
	repo2 := leaveFixture(t, "pending", start, end)
	repo2.Seed("LeaveBalance", map[string]any{
		"id": "prev", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
		"leave_type_id": "annual", "year": year - 1, "balance": 8.0, "used_days": 13.0,
	})
	if _, err := newLeaveTestService(repo2).ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	rows, _, _ = repo2.List(ctx, "LeaveBalance", map[string]any{"year": year}, 10, 0)
	for _, r := range rows {
		if r["year"] == year && r["balance"] != 21-want {
			t.Fatalf("no carry-over: balance row = %v", r)
		}
	}
}

// A leave type with notice refuses a request starting too soon, unless HR
// books it.
func TestCreateLeaveRequest_NoticeDays(t *testing.T) {
	now := day(2027, time.January, 4)
	future := now.AddDate(2, 0, 0)
	repo := leaveFixture(t, "cancelled", future, future)
	ctx := testutil.AdminContext(t)
	if _, err := repo.Update(ctx, "LeaveType", "annual", map[string]any{"min_notice_days": 7}); err != nil {
		t.Fatal(err)
	}
	svc := clockedHRService(repo, now)
	staff := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "associate")
	soon := now.AddDate(0, 0, 2)
	if _, err := svc.CreateLeaveRequest(staff, types.CreateLeaveRequest{LeaveTypeID: "annual", StartDate: soon, EndDate: soon}); err == nil || !strings.Contains(err.Error(), "7 days' notice") {
		t.Fatalf("leave two days out: got %v, want a 7-day notice refusal", err)
	}
	later := now.AddDate(0, 0, 30)
	if _, err := svc.CreateLeaveRequest(staff, types.CreateLeaveRequest{LeaveTypeID: "annual", StartDate: later, EndDate: later.AddDate(0, 0, 3)}); err != nil {
		t.Fatalf("leave a month out: %v", err)
	}
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: soon, EndDate: soon}); err != nil {
		t.Fatalf("HR booking at short notice: %v", err)
	}
}
