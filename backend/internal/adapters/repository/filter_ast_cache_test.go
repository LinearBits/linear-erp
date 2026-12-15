package repository

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestFilterASTCache_ReusesCompiledQuery(t *testing.T) {
	InvalidateFilterASTCache()

	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
	})
	filters := map[string]any{
		"status": "active",
	}

	where1, args1, err := compileEntityFilterQuery(ctx, "Product", filters, 1)
	if err != nil {
		t.Fatalf("first compile failed: %v", err)
	}
	where2, args2, err := compileEntityFilterQuery(ctx, "Product", filters, 1)
	if err != nil {
		t.Fatalf("second compile failed: %v", err)
	}
	if where1 != where2 {
		t.Fatalf("expected cached where clause, got %q vs %q", where1, where2)
	}
	if len(args1) != len(args2) {
		t.Fatalf("expected same arg count, got %d vs %d", len(args1), len(args2))
	}

	keyFilters := entitypolicy.ApplyDefaultArchivedFilter("Product", normalizeAndScopeEntityFilters(ctx, "Product", map[string]any{
		"status": "active",
	}))
	key, err := filterASTCacheKey("Product", 1, keyFilters)
	if err != nil {
		t.Fatalf("cache key failed: %v", err)
	}
	if _, ok := loadCompiledFilterAST(key); !ok {
		t.Fatal("expected compiled filter AST in cache")
	}
}

func TestFilterASTCacheKey_StableForSameFilters(t *testing.T) {
	filters := map[string]any{"status": "open", "company_id": "c-1"}
	key1, err := filterASTCacheKey("Sale", 1, filters)
	if err != nil {
		t.Fatal(err)
	}
	key2, err := filterASTCacheKey("Sale", 1, filters)
	if err != nil {
		t.Fatal(err)
	}
	if key1 != key2 {
		t.Fatalf("expected stable cache key, got %q vs %q", key1, key2)
	}
}

func TestBuildWhereWithSearch_ReusesFilterASTCache(t *testing.T) {
	InvalidateFilterASTCache()

	repo := &PostgresEntityRepository{}
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
	})
	filters := map[string]any{"status": "active"}

	where1, args1, err := repo.buildWhereWithSearch(ctx, "Product", "products", filters, "", nil, 1)
	if err != nil {
		t.Fatalf("first buildWhereWithSearch failed: %v", err)
	}
	where2, args2, err := repo.buildWhereWithSearch(ctx, "Product", "products", filters, "", nil, 1)
	if err != nil {
		t.Fatalf("second buildWhereWithSearch failed: %v", err)
	}
	if where1 != where2 {
		t.Fatalf("expected cached where clause, got %q vs %q", where1, where2)
	}
	if len(args1) != len(args2) {
		t.Fatalf("expected same arg count, got %d vs %d", len(args1), len(args2))
	}

	keyFilters := entitypolicy.ApplyDefaultArchivedFilter("Product", normalizeAndScopeEntityFilters(ctx, "Product", map[string]any{
		"status": "active",
	}))
	key, err := filterASTCacheKey("Product", 1, keyFilters)
	if err != nil {
		t.Fatalf("cache key failed: %v", err)
	}
	if _, ok := loadCompiledFilterAST(key); !ok {
		t.Fatal("expected compileFilterResult path to populate filter AST cache")
	}
}

func TestCompiledFilterASTCacheEvictsOldestAndClears(t *testing.T) {
	InvalidateFilterASTCache()
	t.Cleanup(InvalidateFilterASTCache)
	for i := range filterASTCacheMax {
		storeCompiledFilterAST(strconv.Itoa(i), compiledFilterAST{whereSQL: "WHERE TRUE"})
	}
	storeCompiledFilterAST("0", compiledFilterAST{whereSQL: "WHERE FALSE"})
	if cached, ok := loadCompiledFilterAST("0"); !ok || cached.whereSQL != "WHERE FALSE" {
		t.Fatalf("updated entry = %+v, found = %v", cached, ok)
	}

	for i := range 2 * filterASTCacheMax {
		storeCompiledFilterAST(strconv.Itoa(i+filterASTCacheMax), compiledFilterAST{whereSQL: "WHERE TRUE"})
	}
	if got := len(filterASTCache.entries); got != filterASTCacheMax {
		t.Fatalf("cache size = %d, want %d", got, filterASTCacheMax)
	}
	if _, ok := loadCompiledFilterAST(strconv.Itoa(2*filterASTCacheMax - 1)); ok {
		t.Fatal("oldest entry stayed in the cache")
	}
	key := strconv.Itoa(2 * filterASTCacheMax)
	if _, ok := loadCompiledFilterAST(key); !ok {
		t.Fatal("newest retained entry is missing")
	}

	InvalidateFilterASTCache()
	if _, ok := loadCompiledFilterAST(key); ok {
		t.Fatal("entry survived invalidation")
	}
	storeCompiledFilterAST("after", compiledFilterAST{whereSQL: "WHERE TRUE"})
	if _, ok := loadCompiledFilterAST("after"); !ok {
		t.Fatal("entry could not be stored after invalidation")
	}
}

type uncacheableFilterValue string

func (uncacheableFilterValue) MarshalJSON() ([]byte, error) {
	return nil, errors.New("test filter has no JSON representation")
}

func TestCompileUncacheableUserRoleFilterKeepsCompanyScope(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		Role:      "manager",
	})
	where, args, err := compileEntityFilterQuery(ctx, "UserRole", map[string]any{
		"status": uncacheableFilterValue("active"),
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "OR company_id IS NULL") || len(args) == 0 || args[len(args)-1] != "company-1" {
		t.Fatalf("company scope missing from query %q with arguments %v", where, args)
	}
}
