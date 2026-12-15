package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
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
