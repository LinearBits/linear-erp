package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type roleQueryPool struct {
	dbpkg.Pool
	queries int
}

func (p *roleQueryPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	p.queries++
	return nil, errors.New("stop after routing")
}

func TestEffectiveRoleUsesPrimaryForCurrentAuthorization(t *testing.T) {
	primary := &roleQueryPool{}
	replica := &roleQueryPool{}
	repo := NewUserRepository(dbpkg.NewReadWritePool(primary, replica))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	if _, err := repo.GetEffectiveRoleForUser(ctx, "user-1"); err == nil {
		t.Fatal("expected the probe query to stop")
	}
	if primary.queries != 1 || replica.queries != 0 {
		t.Fatalf("role lookup used primary=%d replica=%d queries", primary.queries, replica.queries)
	}
}

func TestEffectiveUserRolePredicateContract(t *testing.T) {
	for _, required := range []string{
		"ur.deleted_at IS NULL",
		"ur.is_active = true",
		"ur.status IS NULL",
		"BTRIM(ur.status) = ''",
		"LOWER(BTRIM(ur.status)) = 'active'",
		"ur.valid_from IS NULL OR ur.valid_from <= NOW()",
		"ur.expires_at IS NULL OR ur.expires_at > NOW()",
	} {
		if !strings.Contains(effectiveUserRolePredicate, required) {
			t.Errorf("effective role predicate missing %q", required)
		}
	}
}

func TestEveryUserRoleAccessReadUsesEffectivePredicate(t *testing.T) {
	usages := 0
	for _, name := range []string{
		"postgres_user_read.go",
		"postgres_user_roles.go",
		"postgres_user_companies.go",
	} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		usages += strings.Count(string(source), "effectiveUserRolePredicate")
	}
	// Subtract the const definition in user_repo_read.go. ListByTenantForCompany
	// and ListUsers each count and list through one membership clause;
	// GetUserCompaniesForJWT reads company roles and tenant-wide roles; every
	// role lookup for one user goes through effectiveRoleRows.
	if got, want := usages-1, 8; got != want {
		t.Fatalf("effective role predicate usages=%d, want %d access-resolution queries", got, want)
	}
}

// Roles in an archived, switched-off or deleted company grant nothing at
// sign-in, landing, switching or in the per-company checks.
func TestRoleResolutionSkipsClosedCompanies(t *testing.T) {
	for _, required := range []string{"oc.deleted_at IS NULL", "COALESCE(oc.is_active, true)", "NOT COALESCE(oc.archived, false)", "ur.company_id IS NULL OR"} {
		if !strings.Contains(openCompanyRolePredicate, required) {
			t.Fatalf("openCompanyRolePredicate is missing %q", required)
		}
	}
	usages := 0
	for _, name := range []string{"postgres_user_roles.go", "postgres_user_companies.go"} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		usages += strings.Count(string(source), "openCompanyRolePredicate")
	}
	// effectiveRoleRows (every role lookup for one user),
	// UserHasActiveRoleForCompany and GetCompanyAccess.
	if usages != 3 {
		t.Fatalf("openCompanyRolePredicate usages = %d, want 3", usages)
	}
}
