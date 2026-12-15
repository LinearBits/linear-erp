package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type listScopeUsers struct {
	fakeUsers
	filter types.UserListFilter
}

func (r *listScopeUsers) ListUsers(_ context.Context, filter types.UserListFilter) ([]types.User, int64, error) {
	r.filter = filter
	return nil, 0, nil
}

func TestGetUsersCompanyScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		role      string
		requested string
		across    bool
		want      string
	}{
		{name: "company member", role: "tenant_admin", want: "company-1"},
		{name: "platform tenant directory", role: "platform_admin"},
		{name: "platform company picker", role: "platform_admin", requested: "company-1", want: "company-1"},
		{name: "owner across companies", role: "tenant_admin", across: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &listScopeUsers{}
			service := newTestService(t, Deps{Users: repo})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: tc.role,
			})
			if _, err := service.GetUsers(ctx, types.GetUsersRequest{CompanyID: tc.requested, AcrossCompanies: tc.across, Query: "Jones", Page: 3, Size: 25}); err != nil {
				t.Fatal(err)
			}
			if got := repo.filter; got.CompanyID != tc.want || got.TenantID != "tenant-1" ||
				got.Query != "Jones" || got.Limit != 25 || got.Offset != 50 {
				t.Fatalf("list filter = %+v, want requested directory page in company %q", got, tc.want)
			}
		})
	}
}

// Only a tenant administrator may search every company's members.
func TestGetUsersAcrossCompaniesIsForTenantAdmins(t *testing.T) {
	for _, role := range []string{"company_admin", "manager"} {
		repo := &listScopeUsers{}
		service := newTestService(t, Deps{Users: repo})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: role,
		})
		if _, err := service.GetUsers(ctx, types.GetUsersRequest{AcrossCompanies: true}); !apperr.IsForbidden(err) {
			t.Fatalf("%s listing every company: err = %v, want forbidden", role, err)
		}
	}
}
