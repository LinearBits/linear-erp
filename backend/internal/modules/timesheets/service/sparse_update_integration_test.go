//go:build integration

package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	timesheetsservice "github.com/LinearBits/linear-erp/internal/modules/timesheets/service"
	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	entitywire.ManifestEntities([]pluginkit.Manifest{
		entityplugin.BuildPromotedManifest(timesheetstypes.PluginSpec()),
		pluginkit.New("timesheets_it").Title("Timesheets IT").
			EntityWithListPolicy("employee", "employees", pluginkit.FlagStandardIsolation, nil, nil).
			Build(),
	})
}

// A save that carries one side of a pair is checked against the stored row
// (dates and timestamps as the database returns them), and is refused by the
// service's rule, not by a table constraint.
func TestSparseUpdatesAreCheckedAgainstTheStoredRow(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-timesheets-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Timesheets IT")
	employeeID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name)
		VALUES ($1, $2, $3, 'Test', 'Employee')`, employeeID, tenantID, companyID); err != nil {
		t.Fatalf("seed employee: %v", err)
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)),
		Registry: pluginkit.NewServiceRegistry(), TxMgr: typedrepo.NewTxManager(db), DB: db,
	})
	svc := timesheetsservice.New(deps)
	service := func(entity string, configure entityplugin.EntityConfigMutator) *crud.CompositeService {
		cfg := crud.EntityConfigFor(entity, "timesheets")
		configure(&cfg)
		return crud.NewCompositeServiceFromDeps(cfg, deps)
	}
	sheets := service(timesheetstypes.EntityTimesheet, svc.TimesheetConfig())
	entries := service(timesheetstypes.EntityTimesheetEntry, svc.TimesheetEntryConfig())
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-timesheets-user", Role: "manager"})

	refused := func(what string, err error, message string) {
		t.Helper()
		if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), message) {
			t.Fatalf("%s: err = %v, want %q", what, err, message)
		}
	}

	sheet, err := sheets.Create(ctx, map[string]any{
		"name": "September", "employee_id": employeeID, "period_start": "2026-09-01", "period_end": "2026-09-30",
	})
	if err != nil {
		t.Fatalf("create timesheet: %v", err)
	}
	sheetID := sheet["id"].(string)
	_, err = sheets.Update(ctx, sheetID, map[string]any{"period_end": "2026-08-15"})
	refused("end before the stored start", err, "period_end must be on or after period_start")
	_, err = sheets.Update(ctx, sheetID, map[string]any{"period_start": "2026-10-01"})
	refused("start after the stored end", err, "period_end must be on or after period_start")
	if _, err := sheets.Update(ctx, sheetID, map[string]any{"period_end": "2026-09-29"}); err != nil {
		t.Fatalf("shortening the period: %v", err)
	}

	entry, err := entries.Create(ctx, map[string]any{
		"timesheet_id": sheetID, "work_date": "2026-09-10",
		"clock_in": "2026-09-10T08:00:00Z", "clock_out": "2026-09-10T16:00:00Z",
	})
	if err != nil {
		t.Fatalf("create entry: %v", err)
	}
	if entry["hours"] != 8.0 {
		t.Fatalf("hours = %v, want the clocked 8", entry["hours"])
	}
	entryID := entry["id"].(string)
	_, err = entries.Update(ctx, entryID, map[string]any{"hours": 4})
	refused("hours against the stored clocks", err, "hours must match the clock times")
	_, err = entries.Update(ctx, entryID, map[string]any{"clock_out": "2026-09-10T18:00:00Z"})
	refused("clock out against the stored hours", err, "hours must match the clock times")
	_, err = entries.Update(ctx, entryID, map[string]any{"clock_out": "2026-09-10T07:00:00Z"})
	refused("clock out before the stored clock in", err, "clock_out must be after clock_in")
	if _, err := entries.Update(ctx, entryID, map[string]any{"description": "site visit"}); err != nil {
		t.Fatalf("editing the description: %v", err)
	}
	updated, err := entries.Update(ctx, entryID, map[string]any{"clock_out": "2026-09-10T18:00:00Z", "hours": 10})
	if err != nil {
		t.Fatalf("clock out with its hours: %v", err)
	}
	if updated["hours"] != 10.0 {
		t.Fatalf("hours = %v, want 10", updated["hours"])
	}
	_, err = entries.Create(ctx, map[string]any{
		"timesheet_id": sheetID, "work_date": "2026-09-10",
		"clock_in": "2026-09-10T17:00:00Z", "clock_out": "2026-09-10T20:00:00Z",
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("overlapping manual clocked time = %v, want conflict", err)
	}
	if _, err := entries.Create(ctx, map[string]any{
		"timesheet_id": sheetID, "work_date": "2026-09-10",
		"clock_in": "2026-09-10T18:00:00Z", "clock_out": "2026-09-10T20:00:00Z",
	}); err != nil {
		t.Fatalf("adjacent time entries: %v", err)
	}
}
