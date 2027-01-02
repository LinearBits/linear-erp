package b2b

import (
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestContractPartialUpdateKeepsStoredPeriodValid(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	deps := depstest.New(crud.NewCRUDPort(repo))
	NewModule(deps).RegisterRoutes(chi.NewRouter())
	svc := crud.Get(b2btypes.EntityB2bContract)
	if svc == nil {
		t.Fatal("contract service was not registered")
	}
	ctx := testutil.AdminContext(t)
	scope := tenant.FromContext(ctx)
	repo.Seed(b2btypes.EntityB2bContract, map[string]any{
		"id": "contract-1", "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"contract_number": "B2B-1", "customer_id": "customer-1", "status": "draft",
		"start_date": "2026-10-01", "end_date": "2026-10-31",
	})
	for _, patch := range []map[string]any{
		{"start_date": "2026-11-01"}, {"end_date": "2026-09-30"},
	} {
		if _, err := svc.Update(ctx, "contract-1", patch); err == nil {
			t.Fatal("a partial date update must be validated against the stored contract")
		}
	}
	if _, err := svc.Update(ctx, "contract-1", map[string]any{"end_date": "2026-11-30"}); err != nil {
		t.Fatalf("valid contract extension: %v", err)
	}
}

// An edit cannot make an active contract overlap another active contract of
// the customer, which activation refuses: the customer's B2B price would then
// depend on which of the two is read.
func TestActiveContractUpdateRefusesAnOverlap(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	NewModule(depstest.New(crud.NewCRUDPort(repo))).RegisterRoutes(chi.NewRouter())
	svc := crud.Get(b2btypes.EntityB2bContract)
	if svc == nil {
		t.Fatal("contract service was not registered")
	}
	ctx := testutil.AdminContext(t)
	scope := tenant.FromContext(ctx)
	contract := func(id, number, customer, start, end string) map[string]any {
		return map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "contract_number": number,
			"customer_id": customer, "status": "active", "start_date": start, "end_date": end,
		}
	}
	repo.Seed(b2btypes.EntityB2bContract,
		contract("h1", "B2B-1", "customer-1", "2026-01-01", "2026-06-30"),
		contract("h2", "B2B-2", "customer-1", "2026-07-01", "2026-12-31"),
		contract("other", "B2B-3", "customer-2", "2026-01-01", "2026-12-31"),
	)
	for _, patch := range []map[string]any{
		{"end_date": "2026-12-31"},
		{"end_date": nil},
	} {
		if _, err := svc.Update(ctx, "h1", patch); !apperr.IsConflict(err) {
			t.Fatalf("extending B2B-1 over B2B-2 (%v): err %v, want a conflict", patch, err)
		}
	}
	if _, err := svc.Update(ctx, "other", map[string]any{"customer_id": "customer-1"}); !apperr.IsConflict(err) {
		t.Fatalf("moving B2B-3 to a customer with active contracts: err %v, want a conflict", err)
	}
	if _, err := svc.Update(ctx, "h1", map[string]any{"end_date": "2026-05-31"}); err != nil {
		t.Fatalf("shortening a contract: %v", err)
	}
	if _, err := svc.Update(ctx, "h2", map[string]any{"description": "Renewed terms"}); err != nil {
		t.Fatalf("an edit that keeps the days: %v", err)
	}
	repo.Seed(b2btypes.EntityB2bContract, map[string]any{
		"id": "ended", "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"contract_number": "B2B-END", "customer_id": "customer-1", "status": "terminated",
		"contract_value": 100.0,
	})
	if _, err := svc.Update(ctx, "ended", map[string]any{"contract_value": 999.0}); err == nil || !strings.Contains(err.Error(), "terminated contract") {
		t.Fatalf("editing a terminated contract: err %v, want terminated error", err)
	}
}
