package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSearchPageQueryParts_UsesUnifiedSearchBuilderAndColumnValidation(t *testing.T) {
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "companies", "name", "code")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-1",
		CompanyID: "c-1",
	})
	table, whereSQL, args, limit, offset, err := repo.searchPageQueryParts(
		ctx,
		"Company",
		"acme",
		[]string{"name", "code", "unsafe", "bad-column"},
		nil,
		50,
		20,
	)
	if err != nil {
		t.Fatalf("searchPageQueryParts returned error: %v", err)
	}
	if table != "companies" {
		t.Fatalf("expected companies table, got %q", table)
	}
	if limit != 50 || offset != 20 {
		t.Fatalf("unexpected paging values: limit=%d offset=%d", limit, offset)
	}
	if !strings.Contains(whereSQL, "tenant_id = $") {
		t.Fatalf("expected tenant scope in whereSQL, got: %s", whereSQL)
	}
	if strings.Contains(whereSQL, "unsafe") || strings.Contains(whereSQL, "bad-column") {
		t.Fatalf("expected unsupported fields to be filtered out, got: %s", whereSQL)
	}
	searchArgs := 0
	for _, arg := range args {
		if arg == "acme" {
			searchArgs++
		}
	}
	if searchArgs != 1 {
		t.Fatalf("expected one shared search arg, got %d in %#v", searchArgs, args)
	}
}

func TestSearchPageQueryParts_ClampsPagination(t *testing.T) {
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "companies", "name")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	_, _, _, limit, offset, err := repo.searchPageQueryParts(ctx, "Company", "", nil, nil, -5, -1)
	if err != nil {
		t.Fatalf("searchPageQueryParts returned error: %v", err)
	}
	if limit != 50 {
		t.Fatalf("expected default limit 50, got %d", limit)
	}
	if offset != 0 {
		t.Fatalf("expected default offset 0, got %d", offset)
	}
}

func TestBuildWhereWithSearch_UsesStrposSubstringPattern(t *testing.T) {
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "companies", "name")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})

	raw := `50%_off\sale`
	whereSQL, args, err := repo.buildWhereWithSearch(ctx, "Company", "companies", nil, raw, []string{"name"}, 1)
	if err != nil {
		t.Fatalf("buildWhereWithSearch returned error: %v", err)
	}
	if !strings.Contains(whereSQL, "strpos(lower(COALESCE(name::text, '')), lower($") {
		t.Fatalf("expected strpos(lower...) pattern in whereSQL, got: %s", whereSQL)
	}
	if len(args) == 0 {
		t.Fatalf("expected search args, got none")
	}
	gotQ, ok := args[len(args)-1].(string)
	if !ok {
		t.Fatalf("expected final arg to be string, got %T", args[len(args)-1])
	}
	if gotQ != raw {
		t.Fatalf("expected literal search substring %q, got %q", raw, gotQ)
	}
}

func TestBuildWhereWithSearch_UnicodeQuery_CompanyName(t *testing.T) {
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, "companies", "name")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})

	q := "حي"
	whereSQL, args, err := repo.buildWhereWithSearch(ctx, "Company", "companies", nil, q, []string{"name"}, 1)
	if err != nil {
		t.Fatalf("buildWhereWithSearch returned error: %v", err)
	}
	if !strings.Contains(whereSQL, "strpos(") {
		t.Fatalf("expected strpos in whereSQL, got: %s", whereSQL)
	}
	if args[len(args)-1] != q {
		t.Fatalf("expected query arg %q, got %v", q, args[len(args)-1])
	}
}

func TestCompileEntityFilterQuery_EmployeeUsesStandardCompanyFilter(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-2"})
	whereSQL, _, err := compileEntityFilterQuery(ctx, "employee", nil, 1)
	if err != nil {
		t.Fatalf("compileEntityFilterQuery returned error: %v", err)
	}
	if strings.Contains(whereSQL, "ANY(company_ids)") {
		t.Fatalf("did not expect employees.company_ids in whereSQL, got: %s", whereSQL)
	}
	if !strings.Contains(whereSQL, "company_id = $") {
		t.Fatalf("expected standard company_id filter in whereSQL, got: %s", whereSQL)
	}
}

func TestCompileEntityFilterQuery_NonEmployeeUsesDefaultCompanyFilter(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-2"})
	whereSQL, _, err := compileEntityFilterQuery(ctx, "product", nil, 1)
	if err != nil {
		t.Fatalf("compileEntityFilterQuery returned error: %v", err)
	}
	if strings.Contains(whereSQL, "ANY(company_ids)") {
		t.Fatalf("did not expect company_ids fallback for non-employee entity, got: %s", whereSQL)
	}
}

func TestCompileEntityFilterQuery_UserRoleRestrictsNonTenantAdminCompanyVisibility(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-1", CompanyID: "c-1", Role: "manager",
	})
	whereSQL, args, err := compileEntityFilterQuery(ctx, "UserRole", map[string]any{"auth_user_id": "u-1"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(whereSQL, "tenant_id IS NULL") {
		t.Fatalf("non-platform UserRole list must not include global assignments: %s", whereSQL)
	}
	if !strings.Contains(whereSQL, "(company_id = $") || !strings.Contains(whereSQL, "company_id IS NULL") {
		t.Fatalf("UserRole list must include only current-company and tenant-wide assignments: %s", whereSQL)
	}
	if len(args) != 3 || args[0] != "u-1" || args[1] != "t-1" || args[2] != "c-1" {
		t.Fatalf("args=%#v, want user, tenant, company", args)
	}
}

func TestCompileEntityFilterQuery_UserListExcludesNullTenantRows(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	whereSQL, _, err := compileEntityFilterQuery(ctx, "User", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(whereSQL, "tenant_id IS NULL") {
		t.Fatalf("tenant User list must not include platform operator rows: %s", whereSQL)
	}
}

func TestCompileEntityFilterQuery_UserRoleTenantAdminSeesTenantCompanies(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-1", CompanyID: "c-1", Role: "tenant_admin",
	})
	whereSQL, args, err := compileEntityFilterQuery(ctx, "UserRole", map[string]any{"auth_user_id": "u-1"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(whereSQL, "tenant_id IS NULL") {
		t.Fatalf("tenant admin UserRole list must not include global assignments: %s", whereSQL)
	}
	if strings.Contains(whereSQL, "company_id = $") || strings.Contains(whereSQL, "company_id IS NULL") {
		t.Fatalf("tenant admin should see all assignments in its tenant: %s", whereSQL)
	}
	if len(args) != 2 || args[0] != "u-1" || args[1] != "t-1" {
		t.Fatalf("args=%#v, want user and tenant", args)
	}
}

func TestCompileEntityFilterQuery_ProductVariantRequiresActiveParentProduct(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-2"})
	whereSQL, _, err := compileEntityFilterQuery(ctx, "ProductVariant", map[string]any{"company_id": "c-2"}, 1)
	if err != nil {
		t.Fatalf("compileEntityFilterQuery returned error: %v", err)
	}
	if !strings.Contains(whereSQL, `FROM "products" p`) ||
		!strings.Contains(whereSQL, `"product_variants"."product_id"`) {
		t.Fatalf("expected parent product EXISTS guard in whereSQL, got: %s", whereSQL)
	}
	if !strings.Contains(whereSQL, `p."deleted_at" IS NULL`) || !strings.Contains(whereSQL, `p."archived"`) {
		t.Fatalf("expected deleted/archived parent checks in whereSQL, got: %s", whereSQL)
	}
}

func TestCompileEntityFilterQuery_ProductVariantCanIncludeArchivedParentProducts(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-2"})
	whereSQL, _, err := compileEntityFilterQuery(
		ctx,
		"ProductVariant",
		map[string]any{"company_id": "c-2", "include_archived_products": true},
		1,
	)
	if err != nil {
		t.Fatalf("compileEntityFilterQuery returned error: %v", err)
	}
	if strings.Contains(whereSQL, "FROM products p") || strings.Contains(whereSQL, "product_variants.product_id") {
		t.Fatalf("did not expect parent product EXISTS guard when include_archived_products=true, got: %s", whereSQL)
	}
	if strings.Contains(whereSQL, "include_archived_products") {
		t.Fatalf("did not expect include_archived_products to leak into SQL, got: %s", whereSQL)
	}
}
