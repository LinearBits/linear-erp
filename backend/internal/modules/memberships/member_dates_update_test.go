package memberships_test

import (
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/memberships"
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The database refuses an expiry before the join date with a constraint name;
// the save names the two fields, also when it carries one of them.
func TestMemberDatesAreCheckedAgainstTheStoredMember(t *testing.T) {
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Member", map[string]any{
		"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "cust-1", "status": "active",
		"joined_at": "2026-03-01T00:00:00+00:00", "expires_at": "2027-03-01T00:00:00+00:00",
	})
	module := memberships.NewModule(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	module.RegisterRoutes(chi.NewRouter())
	svc := crud.Get("Member")
	ctx := testutil.AdminContext(t)

	for _, patch := range []map[string]any{
		{"expires_at": "2026-02-01"},
		{"joined_at": "2027-04-01T09:00"},
	} {
		if _, err := svc.Update(ctx, "m1", patch); !apperr.IsBadRequest(err) {
			t.Fatalf("patch %v: err = %v, want a validation error", patch, err)
		}
	}
	if _, err := svc.Update(ctx, "m1", map[string]any{"expires_at": "2026-12-31"}); err != nil {
		t.Fatalf("an earlier expiry after the join date: %v", err)
	}
	// A date without an offset is the stored value's local day, as the
	// database reads it: joining on the expiry day is not "after" it.
	repo.Seed("Member", map[string]any{
		"id": "m2", "tenant_id": "tenant-test", "company_id": "company-test", "customer_id": "cust-3", "status": "active",
		"joined_at": "2026-03-01T00:00:00+02:00", "expires_at": "2026-12-31T00:00:00+02:00",
	})
	if _, err := svc.Update(ctx, "m2", map[string]any{"joined_at": "2026-12-31"}); err != nil {
		t.Fatalf("joining on the stored expiry day: %v", err)
	}
	if _, err := svc.Update(ctx, "m1", map[string]any{"expires_at": nil}); err != nil {
		t.Fatalf("clearing the expiry: %v", err)
	}

	create := map[string]any{"customer_id": "cust-2", "joined_at": "2026-03-01", "expires_at": "2026-02-01"}
	if err := membershipsservice.NormalizeMemberCreate(ctx, create); !apperr.IsBadRequest(err) {
		t.Fatalf("create with an expiry before the join date: err = %v", err)
	}
}
