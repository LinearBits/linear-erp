package users

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAssertCanManageUser(t *testing.T) {
	userRepo := &fakeUsers{
		rolesByUserID: map[string]string{
			"admin-1":   "tenant_admin",
			"manager-2": "manager",
			"cashier-1": "cashier",
			"cashier-2": "cashier",
			"moved-1":   "cashier",
		},
		activeCompanyRoles: map[string][]string{"cashier-1": {"co-1"}, "cashier-2": {"co-2"}, "moved-1": {"co-2"}},
	}
	svc := newTestService(t, Deps{Users: userRepo})
	manager := tenant.Scope{TenantID: "t1", CompanyID: "co-1", UserID: "manager-1", Role: "manager"}
	ctx := tenant.WithScope(context.Background(), manager)

	cases := []struct {
		name       string
		target     *types.User
		credential bool
		wantErr    bool
	}{
		{"self", &types.User{ID: "manager-1", TenantID: "t1"}, true, false},
		{"higher rank", &types.User{ID: "admin-1", TenantID: "t1"}, false, true},
		{"equal rank credential change", &types.User{ID: "manager-2", TenantID: "t1", DefaultCompanyID: "co-1"}, true, true},
		{"lower rank same company", &types.User{ID: "cashier-1", TenantID: "t1"}, true, false},
		{"lower rank other company", &types.User{ID: "cashier-2", TenantID: "t1"}, false, true},
		{"left this company, default still here", &types.User{ID: "moved-1", TenantID: "t1", DefaultCompanyID: "co-1"}, true, true},
		{"no role yet, homed here", &types.User{ID: "new-1", TenantID: "t1", DefaultCompanyID: "co-1"}, true, false},
		{"platform_admin role_type", &types.User{ID: "x", TenantID: "t1", RoleType: "platform_admin", DefaultCompanyID: "co-1"}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.assertCanManageUser(ctx, manager, tc.target, tc.credential)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestUpdateUserRefusesDeletedStatus(t *testing.T) {
	svc := newTestService(t, Deps{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"})
	for _, req := range []types.UpdateUserRequest{{Status: "deleted"}, {Status: " Deleted "}} {
		_, err := svc.UpdateUser(ctx, "u-1", req)
		if apperr.HTTPStatus(err) != 422 || !strings.Contains(err.Error(), "Delete user") {
			t.Fatalf("%+v: err = %v, want a validation error pointing to Delete user", req, err)
		}
	}
}

// Only a terminated account ends the employment: suspending a login is an
// access decision, and an inactive employee drops out of payroll.
func TestSyncEmployeeStatusWritesHRStatuses(t *testing.T) {
	cases := []struct{ current, userStatus, want string }{
		{"active", "inactive", "active"},
		{"active", "suspended", "active"},
		{"probation", "deactivated", "probation"},
		{"inactive", "active", "inactive"},
		{"probation", "terminated", "terminated"},
		{"on_leave", "active", "on_leave"},
		{"probation", "active", "probation"},
		{"on_leave", "inactive", "on_leave"},
		{"terminated", "inactive", "terminated"},
		{"resigned", "active", "resigned"},
		{"active", "terminated", "terminated"},
		{"active", "deleted", "active"},
		{"active", "banned", "active"},
	}
	for _, tc := range cases {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee", map[string]any{"id": "e-1", "tenant_id": "t1", "company_id": "c1", "employment_status": tc.current})
		svc := newTestService(t, Deps{CRUD: crud.NewCRUDPort(repo)})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "platform_admin"})
		if err := svc.syncEmployeeStatus(ctx, "e-1", tc.userStatus); err != nil {
			t.Fatal(err)
		}
		row, _ := repo.Get(ctx, "Employee", "e-1")
		if row["employment_status"] != tc.want {
			t.Errorf("%s + user %s: employment_status = %v, want %s", tc.current, tc.userStatus, row["employment_status"], tc.want)
		}
	}
}
