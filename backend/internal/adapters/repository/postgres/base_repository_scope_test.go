package postgres

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

func TestBaseRepositoryValidateScope_RequiresTenantAndCompanyByDefault(t *testing.T) {
	repo := &BaseRepository[map[string]any]{table: "products"}
	ctx := context.Background()
	tenantID, companyID := "", "cmp-1"
	if err := repo.ResolveScope(ctx, &tenantID, &companyID); err == nil {
		t.Fatal("expected missing tenant scope error")
	}
	tenantID, companyID = "ten-1", ""
	if err := repo.ResolveScope(ctx, &tenantID, &companyID); err == nil {
		t.Fatal("expected missing company scope error")
	}
	tenantID, companyID = "ten-1", "cmp-1"
	if err := repo.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		t.Fatalf("expected valid scope, got %v", err)
	}
}

func TestBaseRepositoryValidateScope_AllowsGlobalTables(t *testing.T) {
	repo := &BaseRepository[map[string]any]{table: "tenants"}
	ctx := context.Background()
	tenantID, companyID := "", ""
	if err := repo.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		t.Fatalf("expected global table to allow empty scope, got %v", err)
	}
}

func TestBaseRepositoryListMethods_RequireScopeForScopedTables(t *testing.T) {
	repo := &BaseRepository[map[string]any]{table: "products"}
	ctx := t.Context()

	if _, err := repo.List(ctx, "ten-1", "", store.QueryOptions{}); err == nil {
		t.Fatal("expected List to fail when company scope is missing")
	}
	if _, err := repo.ListData(ctx, "", "cmp-1", store.QueryOptions{}); err == nil {
		t.Fatal("expected ListData to fail when tenant scope is missing")
	}
	if _, err := repo.CountByScope(ctx, "ten-1", ""); err == nil {
		t.Fatal("expected CountByScope to fail when company scope is missing")
	}
	if _, err := repo.Count(ctx, "", "cmp-1", nil); err == nil {
		t.Fatal("expected Count to fail when tenant scope is missing")
	}
}

func TestBaseRepositoryList_CompaniesOmitsCompanyScopePredicate(t *testing.T) {
	repo := &BaseRepository[map[string]any]{table: "companies"}
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	tenantID, companyID := "ten-1", "cmp-1"
	if tenantID != "" {
		args = append(args, tenantID)
		where = append(where, fmt.Sprintf("tenant_id = $%d", len(args)))
	}
	if companyID != "" && repo.requiresCompanyScope() {
		args = append(args, companyID)
		where = append(where, fmt.Sprintf("company_id = $%d", len(args)))
	}
	clause := strings.Join(where, " AND ")
	if strings.Contains(clause, "company_id") {
		t.Fatalf("companies list must not filter by company_id, got %q", clause)
	}
	if !strings.Contains(clause, "tenant_id") {
		t.Fatalf("companies list should filter by tenant_id, got %q", clause)
	}
}

func TestAppendSafeFilterClauses_InOperator(t *testing.T) {
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	where, args = appendSafeFilterClauses(where, args, []store.FilterOption{
		{Field: "id", Op: "in", Value: []string{"p1", "p2"}},
	})
	if len(where) != 2 {
		t.Fatalf("expected 2 predicates, got where=%v", where)
	}
	if !strings.Contains(where[1], "id IN ($") {
		t.Fatalf("expected id IN clause, got %q", where[1])
	}
	if len(args) != 2 || args[0] != "p1" || args[1] != "p2" {
		t.Fatalf("expected two bind args for id list, got %v", args)
	}
}
