package reservations_test

import (
	"context"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	reservations "github.com/LinearBits/linear-erp/internal/modules/reservations"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// While a booking is archived its table is free for others, so restoring it
// is checked like a new claim on its slot.
func TestRestoringAReservationCannotDoubleBookItsTable(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	// Boot wires the manifest's archivable flag into the entity policy.
	entitypolicy.Register("Reservation", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	t.Cleanup(func() {
		crud.SetDefaultRegistryForTest(previous)
		entitypolicy.Unregister("Reservation")
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	at := now.Add(7 * 24 * time.Hour)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TableLayout", map[string]any{"id": "tbl", "tenant_id": "t1", "company_id": "c1", "table_count": 1, "status": "active"})
	booking := func(id string, when time.Time, archived bool) {
		repo.Seed("Reservation", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "table_layout_id": "tbl",
			"status": "scheduled", "reservation_time": when, "party_size": 2, "archived": archived,
		})
	}
	booking("archived", at, true)
	booking("taken", at.Add(30*time.Minute), false)
	booking("elsewhen", at.Add(6*time.Hour), true)
	booking("lastweek", now.Add(-7*24*time.Hour), true)
	booking("lastweek-rebooked", now.Add(-7*24*time.Hour), false)
	module := reservations.NewModule(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: rangeFilterlessCRUD{crud.NewCRUDPort(repo)}, Clock: pluginkit.FixedClock{Fixed: now},
	}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("Reservation")

	if _, err := svc.Restore(ctx, "archived"); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("restoring a booking whose table was booked meanwhile: err = %v, want a conflict", err)
	}
	if _, err := svc.Restore(ctx, "elsewhen"); err != nil {
		t.Fatalf("restoring a booking whose slot is still free: %v", err)
	}
	if _, err := svc.Restore(ctx, "lastweek"); err != nil {
		t.Fatalf("restoring a booking that has ended: %v", err)
	}
}

// rangeFilterlessCRUD drops the time window the mock repository cannot
// evaluate; the availability check re-checks it itself.
type rangeFilterlessCRUD struct{ plugincaps.CRUDPort }

func (c rangeFilterlessCRUD) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	trimmed := map[string]any{}
	for k, v := range filters {
		if k != "reservation_time" {
			trimmed[k] = v
		}
	}
	return c.CRUDPort.ListData(ctx, entity, trimmed, limit, offset)
}
