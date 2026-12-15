package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeHRAccounts records the credentials clear a deletion asks HR for, and
// whether the account still existed at that moment.
type fakeHRAccounts struct {
	plugincaps.HRAccountsPort
	users       *stubUserRepo
	cleared     [][3]string
	accountLeft bool
	err         error
}

func (f *fakeHRAccounts) ClearAccountCredentials(_ context.Context, tenantID, userID, employeeID string) error {
	f.cleared = append(f.cleared, [3]string{tenantID, userID, employeeID})
	_, f.accountLeft = f.users.usersByID[userID]
	return f.err
}

func deletableUser() *stubUserRepo {
	return &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-del-1": {ID: "user-del-1", TenantID: "tenant-1", Email: "del@example.com", EmployeeID: "emp-del-1", Status: "active"},
		},
		usersByEmail: map[string]*types.User{},
	}
}

// adminOfTenant is a tenant admin of tenant-1 deleting someone else.
func adminOfTenant() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "admin-1", Role: "tenant_admin"})
}

// Deleting an account clears the POS PIN and badge of its employee records
// through HR (hr.accounts), before the users row goes (its delete clears
// employees.user_id).
func TestDeleteUser_ClearsEmployeeCredentialsThroughHR(t *testing.T) {
	userRepo := deletableUser()
	deps := testDeps(newStubEntityRepo(), userRepo, nil)
	hr := &fakeHRAccounts{users: userRepo}
	deps.Registry.Register(plugincaps.CapHRAccounts, hr)
	svc := NewServices(deps, userRepo)

	if err := svc.Users.DeleteUser(adminOfTenant(), "user-del-1"); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if len(hr.cleared) != 1 || hr.cleared[0] != [3]string{"tenant-1", "user-del-1", "emp-del-1"} {
		t.Fatalf("HR clears = %v, want one for tenant-1/user-del-1/emp-del-1", hr.cleared)
	}
	if !hr.accountLeft {
		t.Fatal("the credentials were cleared after the account was deleted")
	}
	if _, ok := userRepo.usersByID["user-del-1"]; ok {
		t.Fatal("the account was not deleted")
	}
}

// A failing clear keeps the account: both happen in one transaction.
func TestDeleteUser_KeepsTheAccountWhenHRFails(t *testing.T) {
	userRepo := deletableUser()
	deps := testDeps(newStubEntityRepo(), userRepo, nil)
	hrDown := errors.New("hr down")
	deps.Registry.Register(plugincaps.CapHRAccounts, &fakeHRAccounts{users: userRepo, err: hrDown})
	svc := NewServices(deps, userRepo)

	if err := svc.Users.DeleteUser(adminOfTenant(), "user-del-1"); !errors.Is(err, hrDown) {
		t.Fatalf("DeleteUser with HR failing: err %v, want the HR failure", err)
	}
	if _, ok := userRepo.usersByID["user-del-1"]; !ok {
		t.Fatal("the account was deleted although its credentials were not cleared")
	}
}

// Without HR (kernel-only build, or HR disabled) there are no employee
// records to clear and the account is deleted.
func TestDeleteUser_WithoutHR(t *testing.T) {
	userRepo := deletableUser()
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo)
	if err := svc.Users.DeleteUser(adminOfTenant(), "user-del-1"); err != nil {
		t.Fatalf("DeleteUser without HR: %v", err)
	}
	if _, ok := userRepo.usersByID["user-del-1"]; ok {
		t.Fatal("the account was not deleted")
	}
}
