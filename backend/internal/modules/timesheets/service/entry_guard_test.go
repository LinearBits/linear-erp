package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestTimesheetEntryGuard(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	// The mock ignores range operators; the guard re-checks periods itself.
	repo.ListFilterFunc = func(entity string, f map[string]any, items []map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range items {
			if emp, ok := f["employee_id"].(string); ok && it["employee_id"] != emp {
				continue
			}
			// The guard locks an entry's timesheet by id.
			if id, ok := f["id"].(string); ok && it["id"] != id {
				continue
			}
			out = append(out, it)
		}
		return out
	}
	seed := func(entity string, row map[string]any) {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		repo.Seed(entity, row)
	}
	seed("Employee", map[string]any{"id": "e1"})
	seed("Timesheet", map[string]any{"id": "ts-approved", "employee_id": "e1", "status": "approved", "period_start": "2026-09-01", "period_end": "2026-09-15"})
	seed("Timesheet", map[string]any{"id": "ts-draft", "employee_id": "e1", "status": "draft", "period_start": "2026-09-16", "period_end": "2026-09-30"})
	seed("TimesheetEntry", map[string]any{"id": "att", "timesheet_id": "ts-draft", "employee_id": "e1", "work_date": "2026-09-20", "hours": 8.0, "source": "attendance"})
	seed("TimesheetEntry", map[string]any{"id": "manual", "timesheet_id": "ts-draft", "employee_id": "e1", "work_date": "2026-09-21", "hours": 6.0, "source": "manual", "description": "fix"})
	seed("TimesheetEntry", map[string]any{"id": "paid", "timesheet_id": "ts-approved", "employee_id": "e1", "work_date": "2026-09-10", "hours": 6.0, "source": "manual"})

	reg := pluginkit.NewServiceRegistry()
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg}))
	var cfg crud.EntityConfig
	svc.TimesheetEntryConfig()(&cfg)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})

	entry := func(sheet, date string, hours float64) map[string]any {
		return map[string]any{"timesheet_id": sheet, "work_date": date, "hours": hours}
	}
	cases := []struct {
		name    string
		run     func() error
		wantErr func(error) bool
	}{
		{"manual entry on a draft timesheet", func() error { return cfg.BeforeCreate(ctx, entry("ts-draft", "2026-09-20", 7)) }, nil},
		// The create path: the form sends no employee_id; the entry takes its timesheet's.
		{"a create takes the timesheet's employee", func() error {
			e := entry("ts-draft", "2026-09-23", 7)
			if err := cfg.NormalizeCreate(ctx, e); err != nil {
				return err
			}
			if err := cfg.BeforeCreate(ctx, e); err != nil {
				return err
			}
			if e["employee_id"] != "e1" {
				return apperr.Validation("employee_id not taken from the timesheet")
			}
			return nil
		}, nil},
		{"an entry needs its timesheet", func() error { return cfg.BeforeCreate(ctx, entry("", "2026-09-20", 7)) }, apperr.IsBadRequest},
		{"entry of an approved timesheet", func() error { return cfg.BeforeCreate(ctx, entry("ts-approved", "2026-09-05", 7)) }, apperr.IsConflict},
		{"a generic entry cannot claim to be attendance", func() error {
			e := entry("ts-draft", "2026-09-22", 7)
			e["source"] = "attendance"
			if err := cfg.BeforeCreate(ctx, e); err != nil {
				return err
			}
			if e["source"] != "manual" {
				return apperr.Validation("source kept")
			}
			return nil
		}, nil},
		{"edit an attendance entry", func() error { return cfg.BeforeUpdate(ctx, "att", entry("ts-draft", "2026-09-20", 7)) }, apperr.IsConflict},
		{"edit a manual entry", func() error { return cfg.BeforeUpdate(ctx, "manual", entry("ts-draft", "2026-09-21", 7)) }, nil},
		// The edit form sends the stored record back, unpaid mark included.
		{"an edit echoes the stored record", func() error {
			e := map[string]any{
				"id": "manual", "timesheet_id": "ts-draft", "employee_id": "e1", "work_date": "2026-09-21", "hours": 7.0,
				"source": "manual", "status": "active", "description": "fixed", "clock_in": nil, "clock_out": nil,
				"project_id": nil, "paid_in_run_id": nil,
			}
			if err := cfg.NormalizeUpdate(ctx, "manual", e); err != nil {
				return err
			}
			if _, written := e["paid_in_run_id"]; written {
				return apperr.Validation("the payroll mark is written by the save")
			}
			return cfg.BeforeUpdate(ctx, "manual", e)
		}, nil},
		{"a save cannot mark an entry paid", func() error {
			return cfg.NormalizeUpdate(ctx, "manual", map[string]any{"paid_in_run_id": "run-1"})
		}, apperr.IsBadRequest},
		{"move a manual entry into an approved timesheet", func() error { return cfg.BeforeUpdate(ctx, "manual", entry("ts-approved", "2026-09-02", 7)) }, apperr.IsConflict},
		{"edit an entry of an approved timesheet", func() error { return cfg.BeforeUpdate(ctx, "paid", entry("ts-approved", "2026-09-10", 7)) }, apperr.IsConflict},
		{"delete an attendance entry", func() error { return cfg.BeforeDelete(ctx, "att") }, apperr.IsConflict},
		{"delete an entry of an approved timesheet", func() error { return cfg.BeforeDelete(ctx, "paid") }, apperr.IsConflict},
		{"delete a manual entry", func() error { return cfg.BeforeDelete(ctx, "manual") }, nil},
		{"manual hours up to 24 on a day", func() error { return cfg.BeforeCreate(ctx, entry("ts-draft", "2026-09-21", 18)) }, nil},
		{"manual hours over 24 on a day", func() error { return cfg.BeforeCreate(ctx, entry("ts-draft", "2026-09-21", 18.5)) }, apperr.IsBadRequest},
		{"editing an entry does not count it twice", func() error { return cfg.BeforeUpdate(ctx, "manual", entry("ts-draft", "2026-09-21", 24)) }, nil},
		{"attendance hours do not count toward the manual cap", func() error { return cfg.BeforeCreate(ctx, entry("ts-draft", "2026-09-20", 24)) }, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.run()
			if c.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !c.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestManualTimeRejectsOverlappingClockedEntriesAcrossDays(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = func(_ string, _ map[string]any, rows []map[string]any) []map[string]any {
		return rows
	}
	repo.Seed("TimesheetEntry", map[string]any{
		"id": "overnight", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "active", "source": "manual",
		"work_date": "2026-09-19", "clock_in": "2026-09-19T23:00:00Z", "clock_out": "2026-09-20T06:00:00Z", "hours": 7.0,
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	entry := map[string]any{
		"employee_id": "e1", "status": "active", "source": "manual", "work_date": "2026-09-20",
		"clock_in": "2026-09-20T05:00:00Z", "clock_out": "2026-09-20T09:00:00Z", "hours": 4.0,
	}
	if err := svc.guardManualTime(ctx, "", entry); !apperr.IsConflict(err) {
		t.Fatalf("overlap = %v, want conflict", err)
	}
	entry["clock_in"], entry["hours"] = "2026-09-20T06:00:00Z", 3.0
	if err := svc.guardManualTime(ctx, "", entry); err != nil {
		t.Fatalf("back-to-back entries: %v", err)
	}
}

func TestManualDayCapChecksEveryPersistedEntry(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	const day = "2026-09-19"
	for i := range pagination.InternalScanBatch {
		repo.Seed("TimesheetEntry", map[string]any{
			"id": fmt.Sprintf("entry-%03d", i), "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "active", "source": "manual",
			"work_date": day, "hours": 0.0,
		})
	}
	repo.Seed("TimesheetEntry", map[string]any{
		"id": "z-final", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "status": "active", "source": "manual",
		"work_date": day, "hours": 23.99,
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	row := map[string]any{"employee_id": "e1", "work_date": day, "hours": 0.02}
	if err := svc.guardManualTime(ctx, "", row); !apperr.IsBadRequest(err) {
		t.Fatalf("over the limit = %v, want validation error", err)
	}
	row["hours"] = 0.014
	if err := svc.guardManualTime(ctx, "", row); err != nil {
		t.Fatalf("24 hours when persisted: %v", err)
	}
}

func TestNormalizeEntryHours(t *testing.T) {
	cases := []struct {
		name string
		data map[string]any
		ok   bool
	}{
		{"no hours", map[string]any{}, true},
		{"zero", map[string]any{"hours": 0.0}, true},
		{"a full day", map[string]any{"hours": "24"}, true},
		{"negative", map[string]any{"hours": -1.0}, false},
		{"over a day", map[string]any{"hours": 24.5}, false},
		{"not a number", map[string]any{"hours": "eight"}, false},
		{"clocks in order", map[string]any{"clock_in": "2026-09-21T08:00:00Z", "clock_out": "2026-09-21T16:00:00Z"}, true},
		{"overnight clocks", map[string]any{"clock_in": "2026-09-21T22:00:00Z", "clock_out": "2026-09-22T06:00:00Z"}, true},
		{"clock out before in", map[string]any{"clock_in": "2026-09-21T16:00:00Z", "clock_out": "2026-09-21T08:00:00Z"}, false},
		{"clocks over a day apart", map[string]any{"clock_in": "2026-09-21T08:00:00Z", "clock_out": "2026-09-22T08:30:00Z"}, false},
		{"unparseable clock", map[string]any{"clock_in": "morning"}, false},
		{"hours match the clocks", map[string]any{"hours": 8.0, "clock_in": "2026-09-21T08:00:00Z", "clock_out": "2026-09-21T16:00:00Z"}, true},
		{"hours disagree with the clocks", map[string]any{"hours": 4.0, "clock_in": "2026-09-21T08:00:00Z", "clock_out": "2026-09-21T16:00:00Z"}, false},
		{"payroll mark", map[string]any{"paid_in_run_id": "run-1", "hours": 8.0}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := normalizeEntryHours(tc.data); (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

// A save may carry one of hours, clock_in and clock_out: the rule that hours
// match the clock times is checked against the stored rest of the entry.
func TestTimesheetEntryUpdateChecksTheStoredTimes(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for entity, row := range map[string]map[string]any{
		"Employee":  {"id": "e1"},
		"Timesheet": {"id": "ts-draft", "employee_id": "e1", "status": "draft", "period_start": "2026-09-16", "period_end": "2026-09-30"},
		"TimesheetEntry": {
			"id": "clocked", "timesheet_id": "ts-draft", "employee_id": "e1", "work_date": "2026-09-21", "source": "manual",
			"status": "active", "hours": 8.0, "clock_in": "2026-09-21T08:00:00+00:00", "clock_out": "2026-09-21T16:00:00+00:00",
		},
	} {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		repo.Seed(entity, row)
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()})
	cfg := crud.EntityConfig{EntityName: "TimesheetEntry", Module: "timesheets"}
	New(deps).TimesheetEntryConfig()(&cfg)
	entries := crud.NewCompositeServiceFromDeps(cfg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})

	for _, tc := range []struct {
		name  string
		patch map[string]any
		ok    bool
	}{
		{"hours alone against the stored clocks", map[string]any{"hours": 4.0}, false},
		{"clock out alone against the stored hours", map[string]any{"clock_out": "2026-09-21T18:00:00Z"}, false},
		{"clock out alone before the stored clock in", map[string]any{"clock_out": "2026-09-21T07:00:00Z"}, false},
		{"clock in alone after the stored clock out", map[string]any{"clock_in": "2026-09-21T17:00:00Z"}, false},
		{"a field that is not a time", map[string]any{"description": "site visit"}, true},
		{"clock out with its hours", map[string]any{"clock_out": "2026-09-21T18:00:00Z", "hours": 10.0}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := entries.Update(ctx, "clocked", tc.patch)
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok && !apperr.IsBadRequest(err) {
				t.Fatalf("err = %v, want a validation error", err)
			}
		})
	}
	stored, err := repo.Get(ctx, "TimesheetEntry", "clocked")
	if err != nil || stored["hours"] != 10.0 || stored["clock_in"] != "2026-09-21T08:00:00+00:00" {
		t.Fatalf("stored entry = %v, err = %v", stored, err)
	}

	// A time sent without an offset is read as the database reads it: in the
	// zone the stored times come back in.
	repo.Seed("TimesheetEntry", map[string]any{
		"id": "local", "tenant_id": "t1", "company_id": "c1", "timesheet_id": "ts-draft", "employee_id": "e1",
		"work_date": "2026-09-22", "source": "manual", "status": "active", "hours": 8.0,
		"clock_in": "2026-09-22T08:00:00+03:00", "clock_out": "2026-09-22T16:00:00+03:00",
	})
	if _, err := entries.Update(ctx, "local", map[string]any{"clock_out": "2026-09-22T17:00", "hours": 9.0}); err != nil {
		t.Fatalf("a local clock out with its hours: %v", err)
	}
}

// The hours a submitted timesheet is routed by are the hours it pays: a
// voided entry, and an attendance entry a manual entry superseded, do not count.
func TestApprovalHoursCountPaidEntriesOnly(t *testing.T) {
	entries := []map[string]any{
		{"employee_id": "e1", "work_date": "2026-09-21", "hours": 8.0, "source": "attendance", "status": "active"},
		{"employee_id": "e1", "work_date": "2026-09-21", "hours": 6.0, "source": "manual", "status": "active"},
		{"employee_id": "e1", "work_date": "2026-09-22", "hours": 8.0, "source": "attendance", "status": "active"},
		{"employee_id": "e1", "work_date": "2026-09-23", "hours": 9.0, "source": "attendance", "status": "voided"},
		{"employee_id": "e1", "work_date": "2026-09-24", "hours": 5.0, "source": "manual", "status": "active", "archived": true},
	}
	if got := approvalHours(entries); got != 14 {
		t.Fatalf("approval hours = %v, want 14", got)
	}
}

func TestManualTimeAndEntryTimesheetIgnoreArchivedAndVoidedSheets(t *testing.T) {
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
	repo.Seed("Timesheet",
		map[string]any{"id": "ts-arch", "tenant_id": "t1", "company_id": "c1", "name": "Arch", "employee_id": "e1", "status": "archived", "archived": true, "period_start": "2026-09-01", "period_end": "2026-09-15"},
		map[string]any{"id": "ts-void", "tenant_id": "t1", "company_id": "c1", "name": "Void", "employee_id": "e1", "status": "draft", "voided": true, "period_start": "2026-09-16", "period_end": "2026-09-20"},
		map[string]any{"id": "ts-live", "tenant_id": "t1", "company_id": "c1", "name": "Live", "employee_id": "e1", "status": "draft", "period_start": "2026-09-16", "period_end": "2026-09-30"},
	)
	repo.Seed("TimesheetEntry",
		map[string]any{"id": "e-arch", "tenant_id": "t1", "company_id": "c1", "timesheet_id": "ts-arch", "employee_id": "e1", "work_date": "2026-09-18", "source": "manual", "status": "active", "hours": 20.0, "clock_in": "2026-09-18T08:00:00Z", "clock_out": "2026-09-18T16:00:00Z"},
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for _, sheetID := range []string{"ts-arch", "ts-void"} {
		if _, err := svc.entryTimesheet(ctx, map[string]any{"timesheet_id": sheetID}); !apperr.IsConflict(err) {
			t.Errorf("%s: entryTimesheet = %v, want Conflict", sheetID, err)
		}
	}
	// Stranded manual entries on an archived sheet do not consume the daily 24h cap or block new clock overlaps.
	candidate := map[string]any{
		"timesheet_id": "ts-live", "employee_id": "e1", "work_date": "2026-09-18", "source": "manual",
		"status": "active", "hours": 8.0, "clock_in": "2026-09-18T08:00:00Z", "clock_out": "2026-09-18T16:00:00Z",
	}
	if err := svc.guardManualTime(ctx, "", candidate); err != nil {
		t.Fatalf("archived parent sheet entry blocked live sheet: %v", err)
	}
}
