//go:build integration

package http_test

import (
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	supportmodule "github.com/LinearBits/linear-erp/internal/modules/support"
	ticketsmodule "github.com/LinearBits/linear-erp/internal/modules/tickets"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestHelpdeskNumbersAreServerAssigned creates tickets and support cases
// through the entity services the modules register: each gets the next number
// of its company's series, a number typed by the client is replaced, and a
// create that fails after taking a number gives it back.
func TestHelpdeskNumbersAreServerAssigned(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "IT Helpdesk", "IT Helpdesk HQ")

	deps := httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)), pluginkit.ServiceDeps{
		Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db,
	})
	ticketsmodule.NewModule(deps).RegisterRoutes(chi.NewRouter())
	supportmodule.NewModule(deps).RegisterRoutes(chi.NewRouter())
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-helpdesk-user", Role: "tenant_admin"})

	for _, tc := range []struct{ entity, field, prefix string }{
		{"Ticket", "ticket_number", "TKT"},
		{"SupportCase", "case_number", "CASE"},
	} {
		t.Run(tc.entity, func(t *testing.T) {
			svc := crud.Get(tc.entity)
			if svc == nil {
				t.Fatalf("%s service is not registered", tc.entity)
			}
			create := func(data map[string]any) (map[string]any, error) {
				data["subject"] = "Till drawer jams"
				return svc.Create(scoped, data)
			}
			first, err := create(map[string]any{tc.field: "typed-by-client"})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if got := first[tc.field]; got != tc.prefix+"-000001" {
				t.Fatalf("%s = %v, want %s-000001", tc.field, got, tc.prefix)
			}
			if _, err := create(map[string]any{"assigned_to_id": "no-such-user"}); err == nil {
				t.Fatal("create with an unknown assignee succeeded")
			}
			second, err := create(map[string]any{})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if got := second[tc.field]; got != tc.prefix+"-000002" {
				t.Fatalf("%s = %v, want %s-000002: a failed create must give its number back", tc.field, got, tc.prefix)
			}
		})
	}
}
