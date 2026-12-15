package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// companyAccessRepo answers GetCompanyAccess from per-user assignments.
type companyAccessRepo struct {
	*fakeUsers
	access map[string][]types.UserCompanyAccess
}

func (r companyAccessRepo) GetCompanyAccess(_ context.Context, userID string) ([]types.UserCompanyAccess, error) {
	return r.access[userID], nil
}

// An administrator looking at another person sees that person's companies and
// roles, not the administrator's own reach labelled "admin": a cashier of one
// shop is shown in that shop only, a tenant administrator in every shop.
func TestGetUserCompanies_AnotherAccountShowsItsOwnAccess(t *testing.T) {
	store := testutil.NewMockEntityRepository()
	store.Seed("Company",
		map[string]any{"id": "c-1", "tenant_id": "t1", "name": "Noor Shop", "is_active": true},
		map[string]any{"id": "c-2", "tenant_id": "t1", "name": "Second Shop", "is_active": true},
	)
	store.Seed("UserRole", map[string]any{
		"id": "ur-peer", "auth_user_id": "peer-admin", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true,
	})
	repo := companyAccessRepo{fakeUsers: &fakeUsers{}, access: map[string][]types.UserCompanyAccess{
		"cashier-1": {{UserID: "cashier-1", CompanyID: "c-2", RoleType: "cashier", IsDefault: true}},
	}}
	svc := newTestService(t, Deps{Users: repo, CRUD: crud.NewCRUDPort(store)})
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-1", UserID: "admin-1", Role: "tenant_admin"})

	got, err := svc.GetUserCompanies(admin, "cashier-1")
	if err != nil {
		t.Fatalf("cashier: %v", err)
	}
	if len(got) != 1 || got[0].CompanyID != "c-2" || got[0].Role != "cashier" {
		t.Fatalf("cashier companies = %+v, want only c-2 as cashier", got)
	}

	got, err = svc.GetUserCompanies(admin, "peer-admin")
	if err != nil {
		t.Fatalf("tenant administrator: %v", err)
	}
	if len(got) != 2 || got[0].Role != "tenant_admin" {
		t.Fatalf("tenant administrator companies = %+v, want both as tenant_admin", got)
	}

	if got, err = svc.GetUserCompanies(admin, "stranger"); err != nil || len(got) != 0 {
		t.Fatalf("account with no roles: %+v, %v; want none", got, err)
	}
}
