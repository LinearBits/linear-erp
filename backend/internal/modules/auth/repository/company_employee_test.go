package repository_test

import (
	"context"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type oneUser struct {
	authrepo.UserRepository
	user authtypes.User
}

func (u oneUser) FindByID(context.Context, string) (*authtypes.User, error) {
	user := u.user
	return &user, nil
}

func companyEmployees(t *testing.T, repo *testutil.MockEntityRepository, companyID string) []map[string]any {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: companyID})
	rows, _, err := repo.List(ctx, "Employee", map[string]any{"tenant_id": "t1", "company_id": companyID, "include_archived": true}, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// A member who joins a second company gets an employee record there: the
// till, cash movements and payroll of that company need it.
func TestEnsureCompanyEmployee(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin"})
	member := oneUser{user: authtypes.User{ID: "u1", Email: "Ana@Example.test", FullName: "Ana Lima", Mobile: "555"}}

	t.Run("creates the record in the new company", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee", map[string]any{"id": "e-a", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "email": "ana@example.test"})
		if err := authrepo.EnsureCompanyEmployee(ctx, crud.NewCRUDPort(repo), member, "u1", "t1", "c2", "cashier"); err != nil {
			t.Fatal(err)
		}
		got := companyEmployees(t, repo, "c2")
		if len(got) != 1 || got[0]["user_id"] != "u1" || got[0]["pos_role"] != "cashier" || got[0]["employment_status"] != "active" ||
			got[0]["email"] != "ana@example.test" || got[0]["full_name"] != "Ana Lima" {
			t.Fatalf("c2 employees = %+v", got)
		}
		if err := authrepo.EnsureCompanyEmployee(ctx, crud.NewCRUDPort(repo), member, "u1", "t1", "c2", "manager"); err != nil {
			t.Fatal(err)
		}
		if got := companyEmployees(t, repo, "c2"); len(got) != 1 {
			t.Fatalf("a second grant made another record: %+v", got)
		}
	})

	t.Run("links HR's unlinked record with the member's email", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee", map[string]any{"id": "e-hr", "tenant_id": "t1", "company_id": "c2", "email": "ana@example.test"})
		if err := authrepo.EnsureCompanyEmployee(ctx, crud.NewCRUDPort(repo), member, "u1", "t1", "c2", "cashier"); err != nil {
			t.Fatal(err)
		}
		got := companyEmployees(t, repo, "c2")
		if len(got) != 1 || got[0]["id"] != "e-hr" || got[0]["user_id"] != "u1" {
			t.Fatalf("c2 employees = %+v", got)
		}
	})

	t.Run("leaves someone else's record with the email alone", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee", map[string]any{"id": "e-other", "tenant_id": "t1", "company_id": "c2", "email": "ana@example.test", "user_id": "u9"})
		if err := authrepo.EnsureCompanyEmployee(ctx, crud.NewCRUDPort(repo), member, "u1", "t1", "c2", "cashier"); err != nil {
			t.Fatal(err)
		}
		got := companyEmployees(t, repo, "c2")
		if len(got) != 2 {
			t.Fatalf("c2 employees = %+v", got)
		}
		for _, row := range got {
			if row["id"] == "e-other" && row["user_id"] != "u9" {
				t.Fatalf("someone else's record was relinked: %+v", row)
			}
			if row["id"] != "e-other" && (row["user_id"] != "u1" || row["email"] != nil) {
				t.Fatalf("new record = %+v, want linked to u1 without the taken email", row)
			}
		}
	})

	t.Run("customers get none", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		if err := authrepo.EnsureCompanyEmployee(ctx, crud.NewCRUDPort(repo), member, "u1", "t1", "c2", "customer"); err != nil {
			t.Fatal(err)
		}
		if got := companyEmployees(t, repo, "c2"); len(got) != 0 {
			t.Fatalf("a customer got an employee record: %+v", got)
		}
	})
}
