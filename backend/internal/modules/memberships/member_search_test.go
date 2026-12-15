package memberships_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/memberships"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Global search sends the typed text and no field list. A member's name is
// optional, so with the platform's default fields (name, title, code, status,
// id) a member number found nothing.
func TestMembersAreFoundByNumberEmailAndPhone(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Member", map[string]any{
		"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "cust-1", "status": "active",
		"member_number": "NOOR-MEM-0001", "email": "noor@example.test", "phone": "+201000000001",
	})
	repo.Seed("Member", map[string]any{
		"id": "m2", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "cust-2", "status": "active",
		"member_number": "NOOR-MEM-0002",
	})
	module := memberships.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("Member")
	ctx := testutil.AdminContext(t)

	for _, query := range []string{"NOOR-MEM-0001", "noor@example", "+2010000"} {
		items, total, err := svc.SearchPage(ctx, query, 10, 0)
		if err != nil {
			t.Fatalf("search %q: %v", query, err)
		}
		if total != 1 || len(items) != 1 || items[0]["id"] != "m1" {
			t.Fatalf("search %q found %d member(s) %v, want m1", query, total, items)
		}
	}
	// A status word is not a way to find a member: it matched every one.
	if _, total, err := svc.SearchPage(ctx, "active", 10, 0); err != nil || total != 0 {
		t.Fatalf("search \"active\" found %d member(s), err %v; want none", total, err)
	}
}
