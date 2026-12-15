package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func employeeWriteTestService(repo *testutil.MockEntityRepository) Service {
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.DenyAll{})
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}))
}

func TestEmployeeUpdate_UsesPatchForCompensationPermission(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "full_name": "Staff Member", "email": "staff@example.test",
		"salary": 1000.0, "salary_type": "monthly", "employment_status": "active", "is_system_user": false,
	})
	svc := employeeWriteTestService(repo)
	if _, err := svc.Employees().Update(context.Background(), "e1", map[string]any{"phone": "123"}); err != nil {
		t.Fatalf("editing phone required compensation rights: %v", err)
	}
	stored, err := repo.Get(context.Background(), "Employee", "e1")
	if err != nil || stored["salary"] != 1000.0 || stored["phone"] != "123" {
		t.Fatalf("stored employee = %#v, err = %v", stored, err)
	}
}

// The pay basis decides how the salary is read (monthly to annual pays a
// twelfth, monthly to hourly without a rate pays nothing): changing it is a
// change of pay and needs the same rights.
func TestEmployeeUpdate_RequiresPermissionToChangeThePayBasis(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "full_name": "Staff Member", "email": "staff@example.test",
		"salary": 12000.0, "salary_type": "monthly", "employment_status": "active",
	})
	svc := employeeWriteTestService(repo)
	if _, err := svc.Employees().Update(context.Background(), "e1", map[string]any{"salary_type": "annual"}); !apperr.IsForbidden(err) {
		t.Fatalf("changing the pay basis without compensation rights = %v, want forbidden", err)
	}
	if stored, _ := repo.Get(context.Background(), "Employee", "e1"); stored["salary_type"] != "monthly" {
		t.Fatalf("pay basis changed to %v", stored["salary_type"])
	}
	// A new record without a pay basis still gets the default from the service.
	if _, err := svc.Employees().Create(context.Background(), map[string]any{
		"id": "e2", "full_name": "New Hire", "email": "hire@example.test",
	}); err != nil {
		t.Fatalf("creating an employee without pay details: %v", err)
	}
	if stored, _ := repo.Get(context.Background(), "Employee", "e2"); stored["salary_type"] != "monthly" {
		t.Fatalf("new employee pay basis = %v, want monthly", stored["salary_type"])
	}
}

type payrollOfficer struct{ authztest.DenyAll }

func (payrollOfficer) CheckPermission(context.Context, string, string) error { return nil }

// The update is judged on the stored row with the patch laid over it, so a
// switch to hourly pay is refused while the employee has no hourly rate.
func TestEmployeeUpdate_SwitchingToHourlyNeedsARate(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "full_name": "Staff Member", "email": "staff@example.test",
		"salary": 12000.0, "salary_type": "monthly", "hourly_rate": nil, "employment_status": "active",
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, payrollOfficer{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}))
	if _, err := svc.Employees().Update(context.Background(), "e1", map[string]any{"salary_type": "hourly"}); !apperr.IsBadRequest(err) {
		t.Fatalf("hourly without a rate = %v, want a validation error", err)
	}
	if _, err := svc.Employees().Update(context.Background(), "e1", map[string]any{"salary_type": "hourly", "hourly_rate": 15}); err != nil {
		t.Fatalf("hourly with a rate: %v", err)
	}
}

func TestEmployeeUpdate_RequiresPermissionToClearCompensation(t *testing.T) {
	for _, field := range []string{"salary", "hourly_rate"} {
		for _, raw := range []any{nil, ""} {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Employee", map[string]any{"id": "e1", "full_name": "Staff Member", "email": "staff@example.test"})
			svc := employeeWriteTestService(repo)
			if _, err := svc.Employees().Update(context.Background(), "e1", map[string]any{field: raw}); !apperr.IsForbidden(err) {
				t.Fatalf("clearing %s = %#v: expected forbidden, got %v", field, raw, err)
			}
		}
	}
}

// pos_role is the employee's rank at the till: a generic employee save
// assigns only POS roles below the caller's own, like a system role.
func TestEmployeeWrite_POSRoleIsARoleAssignment(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Till Lead", "email": "lead@example.test",
		"employment_status": "active", "pos_role": "manager",
	})
	svc := employeeWriteTestService(repo)
	as := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
	}

	for _, role := range []string{"tenant_admin", "company_admin", "manager", "invented_role"} {
		if _, err := svc.Employees().Update(as("manager"), "e1", map[string]any{"pos_role": role, "phone": "1"}); role != "manager" && !apperr.IsForbidden(err) {
			t.Fatalf("manager assigning POS role %s = %v, want forbidden", role, err)
		} else if role == "manager" && err != nil {
			t.Fatalf("resending the stored POS role: %v", err)
		}
	}
	if _, err := svc.Employees().Create(as("manager"), map[string]any{
		"id": "e2", "tenant_id": "t1", "company_id": "c1", "full_name": "New Admin", "email": "new@example.test", "pos_role": "admin",
	}); !apperr.IsForbidden(err) {
		t.Fatalf("manager creating a POS admin = %v, want forbidden", err)
	}
	for _, role := range []string{"cashier", ""} {
		if _, err := svc.Employees().Update(as("manager"), "e1", map[string]any{"pos_role": role}); err != nil {
			t.Fatalf("manager setting POS role %q: %v", role, err)
		}
	}
	// A till supervisor signed in by PIN ranks as a supervisor.
	if _, err := svc.Employees().Update(as("pos_supervisor"), "e1", map[string]any{"pos_role": "cashier"}); err != nil {
		t.Fatalf("till supervisor assigning cashier: %v", err)
	}
	if _, err := svc.Employees().Update(as("company_admin"), "e1", map[string]any{"pos_role": "manager"}); err != nil {
		t.Fatalf("company admin assigning manager: %v", err)
	}
}
