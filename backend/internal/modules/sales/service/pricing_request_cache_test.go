package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPricingRequestCache_ReusesActivePriceLists(t *testing.T) {
	ctx := withPricingRequestCache(context.Background())
	cache := pricingRequestCacheFrom(ctx)
	lists := map[string]types.PriceList{"pl-1": {Name: "Retail"}}
	raw := map[string]map[string]any{"pl-1": {"id": "pl-1"}}
	cache.storeActivePriceLists(lists, raw)

	gotLists, gotRaw, ok := pricingRequestCacheFrom(ctx).activePriceLists()
	if !ok || gotLists["pl-1"].Name != "Retail" || gotRaw["pl-1"]["id"] != "pl-1" {
		t.Fatalf("cache miss: ok=%v lists=%v raw=%v", ok, gotLists, gotRaw)
	}
}

func TestWithPricingRequestCache_Idempotent(t *testing.T) {
	ctx := withPricingRequestCache(context.Background())
	first := pricingRequestCacheFrom(ctx)
	ctx2 := withPricingRequestCache(ctx)
	if pricingRequestCacheFrom(ctx2) != first {
		t.Fatal("expected the same request cache")
	}
}

// readCountingCRUD counts the single-row reads and list reads per entity.
type readCountingCRUD struct {
	plugincaps.CRUDPort
	gets, lists map[string]int
}

func (c *readCountingCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	c.gets[entity]++
	return c.CRUDPort.Get(ctx, entity, id)
}

func (c *readCountingCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	c.lists[entity]++
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// A cart reprice or a checkout prices every line against one cache: the
// pricing steps of three lines read the price lists and the company once, a
// product once, and never a product the caller already loaded in its batch.
func TestPricingRequestCache_LinesShareOneRead(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	loaded := map[string]any{"id": "p-loaded", "tenant_id": "t1", "company_id": "c1", "name": "Cumin", "price": 40.0}
	repo.Seed("Product", loaded, map[string]any{"id": "p-other", "tenant_id": "t1", "company_id": "c1", "name": "Pepper", "price": 90.0})
	counting := &readCountingCRUD{CRUDPort: crud.NewCRUDPort(repo), gets: map[string]int{}, lists: map[string]int{}}
	engine := testPricingEngine(counting)
	scoped := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	priceLine := func(ctx context.Context, productID string, want float64) {
		t.Helper()
		base, _, _, err := engine.GetProductBase(ctx, productID)
		if err != nil || base != want {
			t.Fatalf("base price of %s = %v, err %v; want %v", productID, base, err, want)
		}
		price, _, _, err := engine.ApplyPriceListWithContext(ctx, map[string]any{"product_id": productID}, base)
		if err != nil || price != want {
			t.Fatalf("list price of %s = %v, err %v; want %v", productID, price, err, want)
		}
	}

	request := withPricingRequestCache(scoped)
	cachePricingCatalogRows(request, "Product", []map[string]any{loaded})
	for line := 0; line < 3; line++ {
		priceLine(request, "p-loaded", 40)
		priceLine(request, "p-other", 90)
	}
	if counting.gets["Product"] != 1 || counting.gets["Company"] != 1 || counting.lists["PriceList"] != 1 {
		t.Fatalf("one request read products %d times, the company %d times and the price lists %d times; want 1, 1 and 1",
			counting.gets["Product"], counting.gets["Company"], counting.lists["PriceList"])
	}

	// Rows handed over without a request cache go nowhere, and the next
	// request reads again.
	cachePricingCatalogRows(scoped, "Product", []map[string]any{loaded})
	priceLine(withPricingRequestCache(scoped), "p-loaded", 40)
	if counting.gets["Product"] != 2 || counting.lists["PriceList"] != 2 {
		t.Fatalf("the next request read products %d times and the price lists %d times in total; want 2 and 2",
			counting.gets["Product"], counting.lists["PriceList"])
	}
}
