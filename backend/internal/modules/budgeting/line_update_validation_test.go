package budgeting_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/budgeting"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestBudgetLineUpdate_ValidatesStoredPeriod(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("BudgetLine", map[string]any{
		"id": "b1", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Marketing", "budget_id": "budget-1", "account_id": "account-1", "amount": 5000.0,
		"period_start": "2026-03-01", "period_end": "2026-03-31", "status": "draft",
	})
	module := budgeting.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("BudgetLine")
	ctx := testutil.AdminContext(t)
	for _, patch := range []map[string]any{
		{"period_end": "2026-02-28"},
		{"period_start": "2026-04-01"},
	} {
		if _, err := svc.Update(ctx, "b1", patch); err == nil {
			t.Fatalf("accepted reversed budget period: %#v", patch)
		}
	}
	if _, err := svc.Update(ctx, "b1", map[string]any{"period_end": "2026-04-30"}); err != nil {
		t.Fatalf("valid budget extension: %v", err)
	}
	stored, err := repo.Get(ctx, "BudgetLine", "b1")
	if err != nil || stored["period_start"] != "2026-03-01" || stored["period_end"] != "2026-04-30" {
		t.Fatalf("stored budget = %#v, err = %v", stored, err)
	}
}
