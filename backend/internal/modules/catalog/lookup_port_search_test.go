package catalog

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// searchRepo answers QueryEntityPage over fixed products and variants,
// matching Query as a case-insensitive substring of the search fields and
// honouring an "id $in" filter.
type searchRepo struct {
	plugincaps.CRUDPort
	products, variants []map[string]any
}

func (r *searchRepo) QueryEntityPage(_ context.Context, entity string, p plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	rows := r.products
	if entity == "ProductVariant" {
		rows = r.variants
	}
	var ids map[string]bool
	if in, ok := p.Filters["id"].(map[string]any); ok {
		ids = map[string]bool{}
		for _, id := range in["$in"].([]string) {
			ids[id] = true
		}
	}
	var out []map[string]any
	for _, row := range rows {
		if ids != nil && !ids[row["id"].(string)] {
			continue
		}
		if !matchesBoolFilters(row, p.Filters) {
			continue
		}
		if p.Query != "" {
			hit := false
			for _, f := range p.SearchFields {
				if v, _ := row[f].(string); strings.Contains(strings.ToLower(v), strings.ToLower(p.Query)) {
					hit = true
				}
			}
			if !hit {
				continue
			}
		}
		out = append(out, row)
	}
	total := int64(len(out))
	return plugincaps.QueryPageResult{Items: out, Total: &total}, nil
}

// matchesBoolFilters applies the boolean equality filters; a row without the
// flag counts as true (the column defaults of is_active and available_in_pos).
func matchesBoolFilters(row, filters map[string]any) bool {
	for key, want := range filters {
		flag, ok := want.(bool)
		if !ok {
			continue
		}
		got, has := row[key].(bool)
		if !has {
			got = true
		}
		if got != flag {
			return false
		}
	}
	return true
}

func TestCatalogLookupPort_ListsOnlyProductsSoldAtThePOS(t *testing.T) {
	repo := &searchRepo{
		products: []map[string]any{
			{"id": "p-on", "name": "Tea"},
			{"id": "p-off-pos", "name": "Tea bulk", "available_in_pos": false},
			{"id": "p-inactive", "name": "Tea old", "is_active": false},
		},
	}
	port := NewCatalogLookupPort(nil, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, q := range []plugincaps.CatalogProductsQuery{{Limit: 20}, {Search: "tea", Limit: 20}} {
		page, err := port.ListProducts(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || page.Items[0]["id"] != "p-on" {
			t.Fatalf("query %+v listed %v, want only the POS product", q, page.Items)
		}
	}
}

func TestCatalogLookupPort_SearchFindsStyleByVariantCode(t *testing.T) {
	repo := &searchRepo{
		products: []map[string]any{
			{"id": "p-shirt", "name": "Oxford shirt", "sku": "SHIRT"},
			{"id": "p-soap", "name": "Soap", "sku": "SOAP-1", "barcode": "622000111"},
		},
		variants: []map[string]any{
			{"id": "v-m-blue", "product_id": "p-shirt", "sku": "SHIRT-M-BLUE", "barcode": "622000999"},
		},
	}
	port := NewCatalogLookupPort(nil, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	page, err := port.ListProducts(ctx, plugincaps.CatalogProductsQuery{Search: "622000999", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0]["id"] != "p-shirt" || page.Total != 1 {
		t.Fatalf("variant barcode search = %+v (total %d), want the shirt style", page.Items, page.Total)
	}

	// A product matching by its own code is not listed twice.
	page, err = port.ListProducts(ctx, plugincaps.CatalogProductsQuery{Search: "shirt", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0]["id"] != "p-shirt" {
		t.Fatalf("name search = %+v", page.Items)
	}

	// Plain products still match on their own barcode.
	page, err = port.ListProducts(ctx, plugincaps.CatalogProductsQuery{Search: "622000111", Limit: 20})
	if err != nil || len(page.Items) != 1 || page.Items[0]["id"] != "p-soap" {
		t.Fatalf("product barcode search = %+v, %v", page.Items, err)
	}
}

// A term matching products by name never mixes in other styles' variant
// codes: pages stay within the limit and a product is never repeated.
func TestCatalogLookupPort_VariantCodeOnlyWhenNothingElseMatches(t *testing.T) {
	repo := &searchRepo{
		products: []map[string]any{
			{"id": "p-red-mug", "name": "Red mug", "sku": "MUG-1"},
			{"id": "p-shirt", "name": "Oxford shirt", "sku": "SHIRT"},
		},
		variants: []map[string]any{
			{"id": "v1", "product_id": "p-shirt", "sku": "SHIRT-M-RED"},
		},
	}
	port := NewCatalogLookupPort(nil, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	page, err := port.ListProducts(ctx, plugincaps.CatalogProductsQuery{Search: "red", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0]["id"] != "p-red-mug" || page.Total != 1 {
		t.Fatalf("name match page = %+v (total %d), want only the mug", page.Items, page.Total)
	}
}
