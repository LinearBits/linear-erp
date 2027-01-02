package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// submitWhileWaiting commits a submit of the timesheet just before the sync's
// row lock is granted, as a concurrent SubmitTimesheet holding that lock does.
type submitWhileWaiting struct {
	plugincaps.CRUDPort
	repo *testutil.MockEntityRepository
}

func (p submitWhileWaiting) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Timesheet" {
		if _, err := p.repo.Update(ctx, "Timesheet", "ts-draft", map[string]any{"status": "submitted"}); err != nil {
			return nil, 0, err
		}
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestAttendanceSync_DoesNotWriteIntoATimesheetSubmittedMeanwhile(t *testing.T) {
	repo, _, ctx := attendanceTimesheetFixture(t)
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-draft", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h",
		"period_start": "2026-09-01", "period_end": "2026-09-30", "status": "draft",
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: submitWhileWaiting{CRUDPort: crud.NewCRUDPort(repo), repo: repo}, Registry: registry, TxMgr: testTxManager{},
	})).(*DefaultService)

	day := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	in, out := clockTimes(day, 8, 12)
	if _, err := svc.recordAttendance(ctx, types.RecordAttendance{EmployeeID: "emp-h", WorkDate: day, ClockIn: in, ClockOut: out}); err != nil {
		t.Fatal(err)
	}
	if entries := entriesFor(t, repo, ctx); len(entries) != 0 {
		t.Fatalf("attendance wrote into the timesheet submitted while it waited: %v", entries)
	}
}

type ownTimesheetScopeAuthz struct {
	plugincaps.AuthorizationPort
}

func (a ownTimesheetScopeAuthz) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	if entity == "Timesheet" {
		return item["created_by_id"] == tenant.FromContext(ctx).UserID
	}
	return a.AuthorizationPort.PassesDataScope(ctx, entity, item)
}

func (a ownTimesheetScopeAuthz) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	if entity == "Timesheet" {
		out := map[string]any{"created_by_id": tenant.FromContext(ctx).UserID}
		for k, v := range filters {
			out[k] = v
		}
		return out
	}
	return a.AuthorizationPort.ApplyDataScopeToFilters(ctx, entity, filters)
}

func TestGetAttendanceNotOnTimesheet_AppliesTimesheetDataScope(t *testing.T) {
	repo, _, ctx := attendanceTimesheetFixture(t)
	day := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	in, out := clockTimes(day, 8, 12)
	repo.Seed("Employee", map[string]any{"id": "emp-other", "tenant_id": "tenant-test", "company_id": "company-test", "salary_type": "hourly", "full_name": "Other"})
	repo.Seed("Timesheet",
		map[string]any{"id": "ts-own", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Mine", "employee_id": "emp-h", "status": "submitted", "created_by_id": tenant.FromContext(ctx).UserID, "period_start": "2026-09-01", "period_end": "2026-09-30"},
		map[string]any{"id": "ts-peer", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Peer", "employee_id": "emp-other", "status": "submitted", "created_by_id": "someone-else", "period_start": "2026-09-01", "period_end": "2026-09-30"},
	)
	repo.Seed("Attendance",
		map[string]any{"id": "att-own", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-h", "work_date": "2026-09-10", "clock_in": in, "clock_out": out, "timesheet_locked_id": "ts-own"},
		map[string]any{"id": "att-peer", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "emp-other", "work_date": "2026-09-10", "clock_in": in, "clock_out": out, "timesheet_locked_id": "ts-peer"},
	)
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, ownTimesheetScopeAuthz{authztest.RealAuthorizationPort()})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry})).(*DefaultService)

	res, err := svc.GetAttendanceNotOnTimesheet(ctx, types.AttendanceNotOnTimesheetRequest{From: "2026-09-01", To: "2026-09-30"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].TimesheetID != "ts-own" {
		t.Fatalf("items = %+v, want only ts-own within caller data scope", res.Items)
	}
	custCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "cust-u", Role: "customer", CustomerID: "cust-1"})
	if _, err := svc.GetAttendanceNotOnTimesheet(custCtx, types.AttendanceNotOnTimesheetRequest{From: "2026-09-01", To: "2026-09-30"}); !apperr.IsForbidden(err) {
		t.Fatalf("customer caller = %v, want Forbidden", err)
	}
}
