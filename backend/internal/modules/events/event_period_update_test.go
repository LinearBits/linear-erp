package events

import (
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestEventPartialUpdateKeepsStoredPeriodValid(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	deps := depstest.New(crud.NewCRUDPort(repo))
	NewModule(deps).RegisterRoutes(chi.NewRouter())
	ctx := testutil.AdminContext(t)
	scope := tenant.FromContext(ctx)
	for _, entity := range []string{eventstypes.EntityEvent, eventstypes.EntityEventSession} {
		for _, tc := range []struct {
			name  string
			start any
		}{
			{"string value", "2026-10-03T10:00:00Z"},
			{"time value", time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)},
		} {
			t.Run(entity+"/"+tc.name, func(t *testing.T) {
				repo.Seed(entity, map[string]any{
					"id": "event-1", "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
					"name": "Inventory training", "event_id": "parent-1", "title": "Session",
					"status": "draft", "starts_at": tc.start, "ends_at": "2026-10-03T12:00:00Z",
				})
				svc := crud.Get(entity)
				if svc == nil {
					t.Fatal("event service was not registered")
				}
				for _, patch := range []map[string]any{
					{"starts_at": "2026-10-03T13:00:00Z"}, {"ends_at": "2026-10-03T09:00:00Z"},
				} {
					if _, err := svc.Update(ctx, "event-1", patch); err == nil {
						t.Fatal("a partial timestamp update must be validated against the stored event")
					}
				}
				if _, err := svc.Update(ctx, "event-1", map[string]any{"ends_at": "2026-10-03T14:00:00Z"}); err != nil {
					t.Fatalf("valid event extension: %v", err)
				}
			})
		}
	}
}
