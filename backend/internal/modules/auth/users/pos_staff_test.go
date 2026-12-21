package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type posStaffRepo struct {
	*fakeUsers
	created int
}

func (r *posStaffRepo) Create(context.Context, *types.User) error { r.created++; return nil }
func (r *posStaffRepo) Update(context.Context, *types.User) error { return nil }

func TestCreatePosStaff_AccountRoleNeedsRankAboveIt(t *testing.T) {
	for _, tc := range []struct {
		caller, posRole string
		allowed         bool
	}{
		{"manager", "cashier", true},
		{"manager", "", true},
		{"manager", "supervisor", true},
		{"manager", "manager", false},
		{"manager", "pos_admin", false},
		{"company_admin", "manager", true},
		{"company_admin", "pos_admin", false},
		{"tenant_admin", "pos_admin", true},
		{"pos_supervisor", "manager", false},
	} {
		repo := &posStaffRepo{fakeUsers: &fakeUsers{
			companyTenantIDs:   map[string]string{"c1": "t1"},
			activeCompanyRoles: map[string][]string{"caller": {"c1"}},
		}}
		svc := newTestService(t, Deps{Users: repo})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: tc.caller})
		pinSet := false
		_, err := svc.CreatePosStaff(ctx, types.CreatePosStaffRequest{FullName: "Ana", POSRole: tc.posRole}, func(context.Context, string) error {
			pinSet = true
			return nil
		})
		if tc.allowed {
			if err != nil || repo.created != 1 || !pinSet {
				t.Errorf("%s creating %q: err = %v, accounts = %d, PIN set = %t", tc.caller, tc.posRole, err, repo.created, pinSet)
			}
			continue
		}
		if !apperr.IsForbidden(err) || repo.created != 0 {
			t.Errorf("%s creating %q: err = %v, accounts = %d; want forbidden and none", tc.caller, tc.posRole, err, repo.created)
		}
	}
}
