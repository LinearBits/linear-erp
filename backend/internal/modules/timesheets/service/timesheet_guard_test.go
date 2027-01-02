package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTimesheetGuard(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range items {
			if id, ok := f["id"].(string); ok && it["id"] != id {
				continue
			}
			if emp, ok := f["employee_id"].(string); ok && it["employee_id"] != emp {
				continue
			}
			out = append(out, it)
		}
		return out
	}
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Employee", map[string]any{"id": "e-other", "tenant_id": "t1", "company_id": "c2"})
	repo.Seed("Timesheet", map[string]any{"id": "ts-sep", "tenant_id": "t1", "company_id": "c1", "name": "Sep", "employee_id": "e1", "status": "approved", "period_start": "2026-09-01", "period_end": "2026-09-30"})
	repo.Seed("Timesheet", map[string]any{"id": "ts-oct", "tenant_id": "t1", "company_id": "c1", "name": "Oct", "employee_id": "e1", "status": "draft", "period_start": "2026-10-01", "period_end": "2026-10-31"})
	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	for _, tc := range []struct {
		name string
		data map[string]any
		ok   bool
	}{
		{"new period", map[string]any{"employee_id": "e1", "period_start": "2026-11-01", "period_end": "2026-11-30"}, true},
		{"overlaps an existing timesheet", map[string]any{"employee_id": "e1", "period_start": "2026-10-15", "period_end": "2026-11-15"}, false},
		{"another company's employee", map[string]any{"employee_id": "e-other", "period_start": "2026-11-01", "period_end": "2026-11-30"}, false},
		{"no employee", map[string]any{"period_start": "2026-11-01", "period_end": "2026-11-30"}, false},
		{"no period", map[string]any{"employee_id": "e1"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.checkTimesheet(ctx, "", tc.data)
			if (err == nil) != tc.ok {
				t.Fatalf("err=%v want ok=%v", err, tc.ok)
			}
		})
	}

	t.Run("only a workflow action can change status", func(t *testing.T) {
		for _, tc := range []struct{ id, status, start, end string }{
			{"ts-oct", "submitted", "2026-10-01", "2026-10-31"},
			{"ts-sep", "draft", "2026-09-01", "2026-09-30"},
		} {
			row := map[string]any{"id": tc.id, "employee_id": "e1", "period_start": tc.start, "period_end": tc.end, "status": tc.status}
			if err := svc.guardTimesheetUpdate(ctx, tc.id, row); err == nil {
				t.Errorf("direct status edit to %s succeeded", tc.status)
			}
			if err := svc.guardTimesheetUpdate(crud.WithLifecyclePersist(ctx), tc.id, row); err != nil {
				t.Errorf("workflow update to %s: %v", tc.status, err)
			}
		}
	})

	// An approved timesheet is frozen apart from its lifecycle fields and cannot be deleted.
	if err := svc.guardTimesheetUpdate(ctx, "ts-sep", map[string]any{"id": "ts-sep", "employee_id": "e1", "period_end": "2026-09-20", "status": "approved"}); err == nil {
		t.Fatal("an approved timesheet's period was edited")
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-sep", map[string]any{"id": "ts-sep", "employee_id": "e1", "period_start": "2026-09-01", "period_end": "2026-09-30", "status": "approved", "updated_at": "2026-10-01T09:00:00Z"}); err != nil {
		t.Fatalf("lifecycle fields refused: %v", err)
	}
	if err := svc.guardTimesheetDelete(ctx, "ts-sep"); err == nil {
		t.Fatal("an approved timesheet was deleted")
	}
	// A draft may be edited as long as it keeps its own period.
	if err := svc.guardTimesheetUpdate(ctx, "ts-oct", map[string]any{"id": "ts-oct", "employee_id": "e1", "period_start": "2026-10-01", "period_end": "2026-10-20", "status": "draft"}); err != nil {
		t.Fatalf("draft edit refused: %v", err)
	}
}

// A save may move one side of the period only: the order is checked against
// the stored other side.
func TestTimesheetUpdateChecksTheStoredPeriod(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Timesheet", map[string]any{"id": "ts-oct", "tenant_id": "t1", "company_id": "c1", "name": "Oct", "employee_id": "e1", "status": "draft", "period_start": "2026-10-01", "period_end": "2026-10-31"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()})
	cfg := crud.EntityConfig{EntityName: "Timesheet", Module: "timesheets"}
	New(deps).TimesheetConfig()(&cfg)
	sheets := crud.NewCompositeServiceFromDeps(cfg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	for _, patch := range []map[string]any{
		{"period_end": "2026-09-30"},
		{"period_start": "2026-11-01"},
	} {
		if _, err := sheets.Update(ctx, "ts-oct", patch); !apperr.IsBadRequest(err) {
			t.Fatalf("patch %v: err = %v, want a validation error", patch, err)
		}
	}
	if _, err := sheets.Update(ctx, "ts-oct", map[string]any{"period_end": "2026-10-20"}); err != nil {
		t.Fatalf("shortening the period: %v", err)
	}
	stored, err := repo.Get(ctx, "Timesheet", "ts-oct")
	if err != nil || stored["period_start"] != "2026-10-01" || stored["period_end"] != "2026-10-20" {
		t.Fatalf("stored timesheet = %v, err = %v", stored, err)
	}
}

// A project cannot end before it starts, whether both dates come with the
// create or one of them with a later save.
func TestProjectPeriodOrderIsCheckedOnCreateAndOnTheStoredRow(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Project", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Fit-out", "start_date": "2026-10-01", "end_date": "2026-10-31"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()})
	cfg := crud.EntityConfig{EntityName: "Project", Module: "timesheets"}
	New(deps).ProjectConfig()(&cfg)
	projects := crud.NewCompositeServiceFromDeps(cfg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	if _, err := projects.Create(ctx, map[string]any{"name": "Backwards", "start_date": "2026-02-01", "end_date": "2026-01-01"}); !apperr.IsBadRequest(err) {
		t.Fatalf("a project ending before it starts: err = %v, want a validation error", err)
	}
	if _, err := projects.Update(ctx, "p1", map[string]any{"end_date": "2026-09-30"}); !apperr.IsBadRequest(err) {
		t.Fatalf("moving the end before the stored start: err = %v, want a validation error", err)
	}
	if _, err := projects.Update(ctx, "p1", map[string]any{"end_date": "2026-11-15"}); err != nil {
		t.Fatalf("extending the project: %v", err)
	}
}

func TestLockedTimesheetMessageSaysWhatReopensIt(t *testing.T) {
	if got := lockedTimesheetMessage("approved"); got != "an approved timesheet cannot be edited" {
		t.Errorf("approved: %q", got)
	}
	if got := lockedTimesheetMessage("submitted"); got != "a submitted timesheet cannot be edited; the reviewer can reject it to send it back for changes" {
		t.Errorf("submitted: %q", got)
	}
}

func TestTimesheetArchivePreservesSubmittedAndApprovedSheets(t *testing.T) {
	for _, status := range []string{"submitted", "approved"} {
		err := guardTimesheetArchive(t.Context(), "ts", crud.LifecycleArchive, map[string]any{"status": status})
		if !apperr.IsConflict(err) {
			t.Errorf("archive of %s timesheet = %v, want conflict", status, err)
		}
	}
	if err := guardTimesheetArchive(t.Context(), "ts", crud.LifecycleArchive, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("archiving a draft: %v", err)
	}
}

// A timesheet with entries keeps its employee, and its period cannot shrink
// past one of its entries: payroll pays an entry by its own day, so one left
// outside the period could be paid again from the timesheet covering it.
func TestTimesheetUpdateKeepsItsEntriesInside(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Employee", map[string]any{"id": "e2", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Timesheet", map[string]any{"id": "ts-oct", "tenant_id": "t1", "company_id": "c1", "name": "Oct", "employee_id": "e1", "status": "draft", "period_start": "2026-10-01", "period_end": "2026-10-31"})
	repo.Seed("Timesheet", map[string]any{"id": "ts-nov", "tenant_id": "t1", "company_id": "c1", "name": "Nov", "employee_id": "e1", "status": "draft", "period_start": "2026-11-01", "period_end": "2026-11-30"})
	repo.Seed("TimesheetEntry", map[string]any{"id": "te1", "tenant_id": "t1", "company_id": "c1", "timesheet_id": "ts-oct", "employee_id": "e1", "work_date": "2026-10-20", "hours": 8.0, "source": "manual", "status": "active"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	merged := func(over map[string]any) map[string]any {
		row := map[string]any{"id": "ts-oct", "name": "Oct", "employee_id": "e1", "status": "draft", "period_start": "2026-10-01", "period_end": "2026-10-31"}
		for k, v := range over {
			row[k] = v
		}
		return row
	}

	if err := svc.guardTimesheetUpdate(ctx, "ts-oct", merged(map[string]any{"period_end": "2026-10-15"})); !apperr.IsConflict(err) {
		t.Fatalf("shrinking the period past an entry: err = %v, want a conflict", err)
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-oct", merged(map[string]any{"period_start": "2026-10-21"})); !apperr.IsConflict(err) {
		t.Fatalf("moving the start past an entry: err = %v, want a conflict", err)
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-oct", merged(map[string]any{"employee_id": "e2"})); !apperr.IsConflict(err) {
		t.Fatalf("moving a timesheet with entries to another employee: err = %v, want a conflict", err)
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-oct", merged(map[string]any{"period_start": "2026-10-10", "period_end": "2026-10-25"})); err != nil {
		t.Fatalf("a period still covering every entry: %v", err)
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-nov", map[string]any{"id": "ts-nov", "name": "Nov", "employee_id": "e2", "status": "draft", "period_start": "2026-11-01", "period_end": "2026-11-15"}); err != nil {
		t.Fatalf("an empty timesheet may change employee and period: %v", err)
	}
}

func TestTimesheetUpdateGuardsArchivedDatesAndOverlapsBeyond50(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range items {
			if id, ok := f["id"].(string); ok && it["id"] != id {
				continue
			}
			if emp, ok := f["employee_id"].(string); ok && it["employee_id"] != emp {
				continue
			}
			if st, ok := f["status"].(map[string]any); ok && st["$ne"] == it["status"] {
				continue
			}
			out = append(out, it)
		}
		return out
	}
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Timesheet",
		map[string]any{"id": "ts-arch", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "archived", "archived": true, "period_start": "2026-08-01", "period_end": "2026-08-31"},
		map[string]any{"id": "ts-void", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "draft", "voided": true, "period_start": "2026-07-01", "period_end": "2026-07-31"},
		map[string]any{"id": "ts-sub", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "submitted", "period_start": time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), "period_end": time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)},
	)
	for i := 0; i < pagination.InternalScanBatch+10; i++ {
		repo.Seed("Timesheet", map[string]any{
			"id": fmt.Sprintf("ts-old-%03d", i), "tenant_id": "t1", "company_id": "c1", "employee_id": "e1",
			"status": "draft", "period_start": "2025-01-01", "period_end": "2025-01-07",
		})
	}
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-z-real", "tenant_id": "t1", "company_id": "c1", "name": "Real June", "employee_id": "e1",
		"status": "draft", "period_start": "2026-06-10", "period_end": "2026-06-20",
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for _, id := range []string{"ts-arch", "ts-void"} {
		if err := svc.guardTimesheetUpdate(ctx, id, map[string]any{"name": "Edited"}); !apperr.IsConflict(err) {
			t.Errorf("%s: err = %v, want Conflict", id, err)
		}
	}
	// Semantic date comparison allows no-op date echo (time.Time vs YYYY-MM-DD), while new non-lifecycle keys on submitted fail.
	if err := svc.guardTimesheetUpdate(ctx, "ts-sub", map[string]any{"id": "ts-sub", "status": "submitted", "period_start": "2026-09-01", "period_end": "2026-09-30"}); err != nil {
		t.Fatalf("no-op date echo on submitted = %v", err)
	}
	if err := svc.guardTimesheetUpdate(ctx, "ts-sub", map[string]any{"id": "ts-sub", "status": "submitted", "period_start": "2026-09-01", "period_end": "2026-09-30", "notes": "added"}); !apperr.IsConflict(err) {
		t.Fatalf("adding new non-lifecycle key on submitted = %v, want Conflict", err)
	}
	if err := svc.checkTimesheet(ctx, "", map[string]any{"employee_id": "e1", "period_start": "2026-06-15", "period_end": "2026-06-25"}); !apperr.IsConflict(err) {
		t.Fatalf("overlap beyond 50 rows = %v, want Conflict", err)
	}
}
