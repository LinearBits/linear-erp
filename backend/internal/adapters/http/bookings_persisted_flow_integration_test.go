//go:build integration

package http_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Lifecycle actions on stored appointments read the row's own timestamps: a
// no-show is refused before the appointment starts, whatever the caller sends.
func TestBookingsPersistedLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	crud.RegisterEntity("Appointment", "bookings", deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "bookings", entityRepo, func(reg *functions.Registry) {
		bookingsservice.RegisterFunctions(reg, bookingsservice.New(deps))
	})

	future, past := uuid.NewString(), uuid.NewString()
	seed, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seed.Rollback(ctx) }()
	now := time.Now().UTC()
	for _, row := range []struct {
		id    string
		start time.Time
	}{{future, now.Add(48 * time.Hour)}, {past, now.Add(-2 * time.Hour)}} {
		if _, err := seed.Exec(ctx, `
			INSERT INTO appointments (id, tenant_id, company_id, status, appointment_start, appointment_end)
			VALUES ($1, $2, $3, 'draft', $4, $5)`, row.id, tenantID, companyID, row.start, row.start.Add(30*time.Minute)); err != nil {
			t.Fatalf("seed appointment: %v", err)
		}
	}
	if err := seed.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM appointments WHERE id = ANY($1)`, []string{future, past})
	})

	for _, id := range []string{future, past} {
		confirmed := decodeFunctionData(t, doFunctionPostIT(t, handler, "/confirmBooking", map[string]any{
			"id": id,
		}), "confirmBooking")
		if confirmed["status"] != "confirmed" {
			t.Fatalf("confirm %s: status = %#v", id, confirmed["status"])
		}
	}

	early := doFunctionPostIT(t, handler, "/markNoShow", map[string]any{
		"id": future,
	})
	if functionCallSucceeded(early) || !strings.Contains(early.Body.String(), "no-show") {
		t.Fatalf("no-show before start: status=%d body=%s", early.Code, early.Body.String())
	}
	noShow := decodeFunctionData(t, doFunctionPostIT(t, handler, "/markNoShow", map[string]any{
		"id": past,
	}), "markNoShow")
	if noShow["status"] != "no_show" {
		t.Fatalf("no-show after start: status = %#v", noShow["status"])
	}
}

// A double booking of one staff member is refused by the database guard and
// reaches clients as a 422 validation error naming the conflict.
func TestBookingsOverlapMapsToValidationError(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := crud.RegisterEntity("Appointment", "bookings", deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-bookings"})

	staff := "staff-" + uuid.NewString()
	start := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Minute)
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM appointments WHERE staff_id = $1`, staff)
	})
	book := func(offset time.Duration) error {
		_, err := svc.Create(scoped, map[string]any{
			"status": "scheduled", "staff_id": staff,
			"appointment_start": start.Add(offset).Format(time.RFC3339),
			"appointment_end":   start.Add(offset + 30*time.Minute).Format(time.RFC3339),
		})
		return err
	}
	if err := book(0); err != nil {
		t.Fatalf("first booking: %v", err)
	}
	err := book(15 * time.Minute)
	appErr := apperr.NormalizeDBError(err)
	if err == nil || appErr == nil || appErr.Status != http.StatusUnprocessableEntity || !strings.Contains(appErr.Message, "already booked") {
		t.Fatalf("overlap: err=%v mapped=%+v", err, appErr)
	}
	if err := book(30 * time.Minute); err != nil {
		t.Fatalf("back-to-back booking: %v", err)
	}
}

// Appointments need a full date-time: a date-only value is refused before it
// reaches the database, and a midnight booking is an ordinary slot.
func TestBookingsRequireFullDateTime(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := crud.RegisterEntityWithNormalizers("Appointment", "bookings", deps,
		bookingsservice.NormalizeAppointmentCreate, bookingsservice.NormalizeAppointmentUpdate)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-bookings"})

	staff := "staff-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM appointments WHERE staff_id = $1`, staff)
	})
	day := time.Now().UTC().Add(96 * time.Hour).Format(time.DateOnly)
	book := func(start, end string) error {
		_, err := svc.Create(scoped, map[string]any{
			"status": "scheduled", "staff_id": staff, "appointment_start": start, "appointment_end": end,
		})
		return err
	}
	for _, tc := range []struct{ start, end string }{
		{day, day},
		{day + "T09:00:00Z", day},
		{day + "T09:00", day + "T09:30"},
	} {
		err := book(tc.start, tc.end)
		var appErr *apperr.AppError
		if !errors.As(err, &appErr) ||
			appErr.Status != http.StatusUnprocessableEntity || !strings.Contains(appErr.Message, "RFC 3339") {
			t.Fatalf("book(%q, %q): err=%v", tc.start, tc.end, err)
		}
	}
	if err := book(day+"T00:00:00Z", day+"T00:30:00Z"); err != nil {
		t.Fatalf("midnight booking: %v", err)
	}
	err := book(day+"T00:15:00Z", day+"T00:45:00Z")
	if appErr := apperr.NormalizeDBError(err); err == nil || appErr == nil ||
		appErr.Status != http.StatusUnprocessableEntity || !strings.Contains(appErr.Message, "already booked") {
		t.Fatalf("overlapping midnight booking: err=%v", err)
	}
}
