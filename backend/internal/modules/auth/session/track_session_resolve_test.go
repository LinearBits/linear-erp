package session

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestResolveEmployeeIDByAuthUserID_RejectsCrossTenantEmployee(t *testing.T) {
	defSvc := serviceWithEmployees(map[string]any{"id": "emp-1", "tenant_id": "tenant-other", "user_id": "auth-1"})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-local",
		UserID:   "admin-user",
		Role:     "tenant_admin",
	})
	got := defSvc.resolveEmployeeIDByAuthUserID(ctx, "auth-1")
	if got != "" {
		t.Fatalf("expected empty employee id for cross-tenant row, got %q", got)
	}
}

func TestResolveEmployeeIDByAuthUserID_SkipsFallbackWithoutTenantScope(t *testing.T) {
	defSvc := serviceWithEmployees(map[string]any{"id": "emp-1", "tenant_id": "tenant-a", "user_id": "auth-1"})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "admin-user",
		Role:   "platform_admin",
	})
	got := defSvc.resolveEmployeeIDByAuthUserID(ctx, "auth-1")
	if got != "" {
		t.Fatalf("expected empty employee id without tenant scope, got %q", got)
	}
}

func serviceWithEmployees(rows ...map[string]any) *Service {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", rows...)
	port := crud.NewCRUDPort(repo)
	return newTestService(Deps{CRUD: port, HR: plugincaps.NewCRUDHRLookup(port)})
}

func TestResolveEmployeeIDByEmail_MatchesTrimmedLowerCase(t *testing.T) {
	defSvc := serviceWithEmployees(map[string]any{"id": "emp-1", "tenant_id": "tenant-a", "company_id": "co-1", "email": "cashier@example.com"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-a", CompanyID: "co-1", UserID: "u-1", Role: "cashier"})
	if got := defSvc.resolveEmployeeIDByEmail(ctx, "  Cashier@Example.COM "); got != "emp-1" {
		t.Fatalf("employee id = %q, want emp-1", got)
	}
}

// A person with no employee record in the session's company simply has none:
// tracking the session neither creates an HR employee nor repoints the
// account's employee link (employees are created by HR).
func TestResolveTrackSessionEmployeeID_NoRecordInCompanyCreatesNothing(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "emp-a", "tenant_id": "t-1", "company_id": "co-a", "user_id": "u-1", "email": "tarek@example.com"})
	port := crud.NewCRUDPort(repo)
	user := &authtypes.User{ID: "u-1", TenantID: "t-1", Email: "tarek@example.com", DefaultCompanyID: "co-a"}
	svc := newTestService(Deps{CRUD: port, HR: plugincaps.NewCRUDHRLookup(port), Users: &fakeUserRepo{
		findByIDForAuth: func(context.Context, string) (*authtypes.User, error) { return user, nil },
	}})
	scope := tenant.Scope{TenantID: "t-1", CompanyID: "co-b", UserID: "u-1", Role: "manager"}
	got, err := svc.resolveTrackSessionEmployeeID(tenant.WithScope(context.Background(), scope), scope, "u-1", "", "s-1", "t-1", "co-b")
	if err != nil || got != "" {
		t.Fatalf("employee = %q, %v; want none", got, err)
	}
	if n, _ := repo.Count(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1"}), "Employee", map[string]any{}); n != 1 {
		t.Fatalf("employees = %d, want 1 (none created)", n)
	}
	if user.EmployeeID != "" {
		t.Fatalf("account employee link set to %q", user.EmployeeID)
	}
}

func TestResolveTrackSessionEmployeeID_IgnoresClientEmployeeID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-victim", "tenant_id": "t-1", "company_id": "co-a", "user_id": "u-victim", "email": "victim@example.com",
	})
	port := crud.NewCRUDPort(repo)
	user := &authtypes.User{ID: "u-attacker", TenantID: "t-1", Email: "attacker@example.com", DefaultCompanyID: "co-a"}
	svc := newTestService(Deps{CRUD: port, HR: plugincaps.NewCRUDHRLookup(port), Users: &fakeUserRepo{
		findByIDForAuth: func(context.Context, string) (*authtypes.User, error) { return user, nil },
	}})
	scope := tenant.Scope{TenantID: "t-1", CompanyID: "co-a", UserID: "u-attacker", Role: "cashier"}
	got, err := svc.resolveTrackSessionEmployeeID(tenant.WithScope(context.Background(), scope), scope, "u-attacker", "emp-victim", "s-1", "t-1", "co-a")
	if err != nil || got != "" {
		t.Fatalf("employee = %q, %v; want empty (must ignore client employee_id)", got, err)
	}
	if user.EmployeeID != "" {
		t.Fatalf("attacker user.EmployeeID mutated to %q", user.EmployeeID)
	}
	victim, _ := port.Get(tenant.WithScope(context.Background(), scope), "Employee", "emp-victim")
	if victim["user_id"] != "u-victim" {
		t.Fatalf("victim employee user_id mutated to %v", victim["user_id"])
	}
}
