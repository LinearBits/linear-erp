//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	schedservice "github.com/LinearBits/linear-erp/internal/modules/scheduling/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEmployeeDepartureReschedulesThroughLastWorkingDay(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID := testutil.FlowTestTenantUUID
	const companyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d3105"
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Departure Flow")

	employeeID, scheduleID := uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		for _, item := range []struct{ sql, id string }{
			{"DELETE FROM event_outbox WHERE company_id = $1", companyID},
			{"DELETE FROM shifts WHERE schedule_id = $1", scheduleID},
			{"DELETE FROM schedules WHERE id = $1", scheduleID},
			{"DELETE FROM employees WHERE id = $1", employeeID},
		} {
			if _, err := db.Exec(cleanup, item.sql, item.id); err != nil {
				t.Errorf("cleanup departure fixture: %v", err)
			}
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const zone = "America/Chicago"
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	week := time.Now().In(loc).AddDate(0, 0, 7)
	day := time.Date(week.Year(), week.Month(), week.Day(), 0, 0, 0, 0, loc)
	earlier, later := day.AddDate(0, 0, -1), day.AddDate(0, 0, 1)
	exec(`UPDATE companies SET timezone = $1 WHERE id = $2`, zone, companyID)
	exec(`INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, employment_status, hire_date)
   VALUES ($1, $2, $3, 'Departure', 'Fixture', 'Departure Fixture', 'active', $4)`, employeeID, tenantID, companyID, earlier.AddDate(0, -3, 0).Format(time.DateOnly))
	exec(`INSERT INTO schedules (id, tenant_id, company_id, name, start_date, end_date, timezone, status)
   VALUES ($1, $2, $3, 'Departure week', $4, $5, $6, 'published')`, scheduleID, tenantID, companyID, earlier.Format(time.DateOnly), later.Format(time.DateOnly), zone)
	before, last, after := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, shift := range []struct {
		id    string
		start time.Time
	}{
		{before, earlier.Add(12 * time.Hour)}, {last, day.Add(12 * time.Hour)}, {after, later},
	} {
		exec(`INSERT INTO shifts (id, tenant_id, company_id, schedule_id, employee_id, shift_start, shift_end, status)
    VALUES ($1, $2, $3, $4, $5, $6, $7, 'published')`, shift.id, tenantID, companyID, scheduleID, employeeID, shift.start, shift.start.Add(time.Hour))
	}

	txMgr := typedrepo.NewTxManager(db)
	repo := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	pending := outbox.NewPostgresOutbox(db)
	deps := httpTestDepsWith(repo, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: txMgr, Outbox: pending})
	people := hrservice.NewService(deps)
	crud.Register("Employee", people.Employees())
	scheduler := schedservice.New(deps)
	bus := events.NewBus()
	scheduler.RegisterSubscribers(bus)
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-departure", "tenant_admin")(
		adaptershttp.NewEntityHandler(repo, txMgr, nil, pending, testPlatformAuthPort{}).Routes(),
	)
	patch := func(data map[string]any) {
		t.Helper()
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPatch, "/Employee/"+employeeID, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("employee update: HTTP %d %s", rec.Code, rec.Body.String())
		}
	}
	deliver := func(kind events.Type) {
		t.Helper()
		event := events.Event{Type: kind, TenantID: tenantID, CompanyID: companyID, EntityID: employeeID}
		if err := db.QueryRow(ctx, `SELECT created_at FROM event_outbox WHERE company_id = $1 AND entity_id = $2 AND event_type = $3`,
			companyID, employeeID, kind).Scan(&event.Timestamp); err != nil {
			t.Fatalf("persisted event %s: %v", kind, err)
		}
		if ok, delivered := bus.PublishSkipping(ctx, event, nil); !ok || len(delivered) != 1 {
			t.Fatalf("deliver %s: success=%v subscribers=%v", kind, ok, delivered)
		}
	}
	assertStatus := func(id, want string) {
		t.Helper()
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM shifts WHERE id = $1`, id).Scan(&status); err != nil || status != want {
			t.Fatalf("shift status %q, want %q: %v", status, want, err)
		}
	}
	assertEmployee := func(employment, leaving string) {
		t.Helper()
		var gotEmployment, gotLeaving string
		if err := db.QueryRow(ctx, `SELECT employment_status, COALESCE(leaving_status, '') FROM employees WHERE id = $1`, employeeID).
			Scan(&gotEmployment, &gotLeaving); err != nil || gotEmployment != employment || gotLeaving != leaving {
			t.Fatalf("employee is %q leaving %q, want %q leaving %q: %v", gotEmployment, gotLeaving, employment, leaving, err)
		}
	}
	// They work until the day itself, and are off the roster after it.
	patch(map[string]any{"employment_status": "resigned", "termination_date": day.Format(time.DateOnly)})
	assertEmployee("active", "resigned")
	deliver(events.EmployeeTerminationDateChanged)
	assertStatus(before, "published")
	assertStatus(last, "published")
	assertStatus(after, "cancelled")

	if _, err := db.Exec(ctx, `DELETE FROM event_outbox WHERE company_id = $1`, companyID); err != nil {
		t.Fatal(err)
	}
	patch(map[string]any{"termination_date": earlier.Format(time.DateOnly)})
	hours := hrservice.NewEmploymentDayJob(db, people, nil)
	if err := hours.RunAt(ctx, earlier.Add(23*time.Hour)); err != nil {
		t.Fatal(err)
	}
	assertEmployee("active", "resigned")
	if err := hours.RunAt(ctx, day); err != nil {
		t.Fatal(err)
	}
	assertEmployee("resigned", "")
	archive := doFunctionPostIT(t, handler, "/Employee/"+employeeID+"/archive", map[string]any{})
	if archive.Code != http.StatusOK {
		t.Fatalf("archive employee before the outbox delivers: HTTP %d %s", archive.Code, archive.Body.String())
	}
	deliver(events.EmployeeTerminationDateChanged)
	assertStatus(before, "published")
	assertStatus(last, "cancelled")
}
