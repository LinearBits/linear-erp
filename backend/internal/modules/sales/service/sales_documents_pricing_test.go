package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSalesDocumentBatchesCatalogReads(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	items := make([]any, docpricing.MaxLines)
	for i := range items {
		id := fmt.Sprintf("p%d", i)
		repo.Seed("Product", map[string]any{
			"id": id, "name": id, "tenant_id": "t1", "company_id": "c1", "price": 2.0,
		})
		items[i] = map[string]any{"product_id": id, "quantity": 1.0}
	}
	repo.Seed("ProductVariant",
		map[string]any{
			"id": "retired", "product_id": "p1", "tenant_id": "t1", "company_id": "c1", "is_active": false,
		},
		map[string]any{
			"id": "v1", "product_id": "p0", "tenant_id": "t1", "company_id": "c1", "is_active": true,
			"name": "Red", "pricing_mode": "fixed", "price": 3.0,
		},
	)
	items[0].(map[string]any)["product_variant_id"] = "v1"
	counting := &readCountingCRUD{CRUDPort: crud.NewCRUDPort(repo), gets: map[string]int{}, lists: map[string]int{}}
	svc := &DefaultService{pricing: testPricingEngine(counting)}
	hooks := salesDocumentHooks{
		deps:      pluginkit.ServiceDeps{CRUD: counting},
		catalog:   plugincaps.NewCRUDCatalogLookup(counting),
		taxer:     flatTaxer(0),
		listPrice: svc.salesDocumentListPrice,
	}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	doc := map[string]any{"items": items}
	if err := hooks.price(ctx, "c1", doc); err != nil {
		t.Fatal(err)
	}
	if got := conv.ToFloat64(doc["total"]); got != 2*docpricing.MaxLines+1 {
		t.Fatalf("total = %v", got)
	}
	if counting.lists["Product"] != 1 || counting.lists["ProductVariant"] != 2 ||
		counting.gets["Product"] != 0 || counting.gets["ProductVariant"] != 0 ||
		counting.lists["PriceList"] != 1 || counting.gets["Company"] != 1 {
		t.Fatalf("catalog reads = lists %v, gets %v", counting.lists, counting.gets)
	}
}

func TestSalesDocumentRejectsExcessLinesBeforeCatalogReads(t *testing.T) {
	counting := &readCountingCRUD{
		CRUDPort: crud.NewCRUDPort(testutil.NewMockEntityRepository()), lists: map[string]int{},
	}
	items := make([]any, docpricing.MaxLines+1)
	for i := range items {
		items[i] = map[string]any{"product_id": "p1"}
	}
	err := checkSalesDocumentLines(t.Context(), plugincaps.NewCRUDCatalogLookup(counting), map[string]any{"items": items})
	if err == nil || !strings.Contains(err.Error(), "at most") || len(counting.lists) != 0 {
		t.Fatalf("oversized document made %v calls, err %v", counting.lists, err)
	}
}

type manyVariantsCatalog struct {
	plugincaps.CatalogLookupPort
	calls int
}

func (c *manyVariantsCatalog) ListVariantRecords(
	_ context.Context,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	c.calls++
	if filters["is_active"] != true || filters["__skip_total"] != true || limit > pagination.InternalScanBatch || offset != 0 {
		return nil, 0, fmt.Errorf("unexpected variant request: %v limit=%d offset=%d", filters, limit, offset)
	}
	ids := filters["product_id"].(map[string]any)["$in"].([]string)
	if c.calls == 1 && slices.Contains(ids, "many") && slices.Contains(ids, "one") {
		rows := make([]map[string]any, limit)
		for i := range rows {
			rows[i] = map[string]any{"product_id": "many"}
		}
		return rows, 0, nil
	}
	if c.calls == 2 && slices.Equal(ids, []string{"one"}) {
		return []map[string]any{{"product_id": "one"}}, 0, nil
	}
	return nil, 0, fmt.Errorf("unexpected product IDs: %v", ids)
}

func TestSalesDocumentChecksRemainingProductsAfterFullVariantPage(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"one", "many"} {
		repo.Seed("Product", map[string]any{"id": id, "name": id, "tenant_id": "t1", "company_id": "c1"})
	}
	catalog := &manyVariantsCatalog{CatalogLookupPort: plugincaps.NewCRUDCatalogLookup(crud.NewCRUDPort(repo))}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	items := []any{map[string]any{"product_id": "one"}, map[string]any{"product_id": "many"}}
	err := checkSalesDocumentLines(ctx, catalog, map[string]any{"items": items})
	if err == nil || !strings.Contains(err.Error(), "choose the variant of one") || catalog.calls != 2 {
		t.Fatalf("wanted first line refused after two calls, got %v after %d calls", err, catalog.calls)
	}
}
