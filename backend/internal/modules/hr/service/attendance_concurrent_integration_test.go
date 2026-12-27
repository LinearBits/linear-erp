//go:build integration

package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/hr"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// tickingClock is a second later each time it is read, as two taps are.
type tickingClock struct {
	start time.Time
	reads atomic.Int64
}

func (c *tickingClock) Now(context.Context) time.Time {
	return c.start.Add(time.Duration(c.reads.Add(1)) * time.Second)
}

func TestClockAttendance_DoubleTapOpensOneShift(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	entitywire.ManifestEntities([]pluginkit.Manifest{
		(&hr.HRModule{}).Manifest(),
		pluginkit.New("attendance_it").Title("Attendance IT").
			EntityWithPolicy("timesheet", "timesheets", pluginkit.FlagTenantScoped|pluginkit.FlagCompanyScoped).
			EntityWithPolicy("timesheetentry", "timesheet_entries", pluginkit.FlagTenantScoped|pluginkit.FlagCompanyScoped).
			EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped).
			EntityWithPolicy("companysettings", "company_settings", pluginkit.FlagTenantScoped|pluginkit.FlagCompanyScoped).
			EntityWithPolicy("systemsetting", "system_settings", pluginkit.FlagStandardIsolation).
			Build(),
	})

	tenantID, companyID, employeeID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Double tap", "Double tap")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"attendance", "employees", "workspace_members", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id::text = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id::text = $1`, tenantID)
	})
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`, []any{userID, tenantID, userID + "@example.test"}},
		{`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, user_id) VALUES ($1, $2, $3, 'Clocker', 'active', $4)`,
			[]any{employeeID, tenantID, companyID, userID}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}

	svc := hrservice.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), DB: pool, TxMgr: postgres.NewTxManager(pool),
		Registry: pluginkit.NewServiceRegistry(), Config: testutil.Config(),
		Clock: &tickingClock{start: time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)},
	}))
	me := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "staff"})
	tap := func() error {
		_, err := svc.ClockAttendance(me, types.ClockAttendanceRequest{Action: "in"})
		return err
	}
	errs := testutil.RunWhileLocked(ctx, t, pool, "attendance:"+employeeID, tap, tap)
	if (errs[0] == nil) == (errs[1] == nil) || !apperr.IsConflict(firstError(errs)) {
		t.Fatalf("two taps = %v, want one clock-in and one conflict", errs)
	}
	var shifts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM attendance WHERE employee_id = $1`, employeeID).Scan(&shifts); err != nil || shifts != 1 {
		t.Fatalf("shifts after two taps = %d (%v), want 1", shifts, err)
	}
}

func firstError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
