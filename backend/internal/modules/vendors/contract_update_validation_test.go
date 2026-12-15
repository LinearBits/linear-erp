package vendors_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/vendors"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestVendorContractUpdate_ValidatesStoredDateRange(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("VendorContract", map[string]any{
		"id": "c1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Contract",
		"start_date": "2026-03-01", "end_date": "2026-03-31", "status": "draft",
	})
	module := vendors.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("VendorContract")
	ctx := testutil.AdminContext(t)
	for _, patch := range []map[string]any{
		{"end_date": "2026-02-01"},
		{"start_date": "2026-04-01"},
		{"end_date": "2026-02-30"},
		{"start_date": true},
	} {
		if _, err := svc.Update(ctx, "c1", patch); err == nil {
			t.Fatalf("accepted invalid contract patch: %#v", patch)
		}
	}
	if _, err := svc.Update(ctx, "c1", map[string]any{"end_date": "2026-04-30"}); err != nil {
		t.Fatalf("valid date update: %v", err)
	}
	stored, err := repo.Get(ctx, "VendorContract", "c1")
	if err != nil || stored["start_date"] != "2026-03-01" || stored["end_date"] != "2026-04-30" {
		t.Fatalf("stored contract = %#v, err = %v", stored, err)
	}
}
