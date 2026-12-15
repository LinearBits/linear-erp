package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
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
		want      string
	}{
		{name: "company member", role: "tenant_admin", want: "company-1"},
		{name: "platform tenant directory", role: "platform_admin"},
		{name: "platform company picker", role: "platform_admin", requested: "company-1", want: "company-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &listScopeUsers{}
			service := newTestService(t, Deps{Users: repo})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: tc.role,
			})
			if _, err := service.GetUsers(ctx, types.GetUsersRequest{CompanyID: tc.requested, Query: "Jones", Page: 3, Size: 25}); err != nil {
				t.Fatal(err)
			}
			if got := repo.filter; got.CompanyID != tc.want || got.TenantID != "tenant-1" ||
				got.Query != "Jones" || got.Limit != 25 || got.Offset != 50 {
				t.Fatalf("list filter = %+v, want requested directory page in company %q", got, tc.want)
			}
		})
	}
}
