package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type pricingRequestCacheKey struct{}

// pricingRequestCache holds what pricing reads while one request prices its
// lines: the active price lists, the company, the catalog rows of the lines
// and the customer with its contracts and memberships. A cart reprice, a
// promotion preview or a checkout attaches one cache for all its lines
// (the pricing graph's steps are handed the same context), so none of these
// is read again for every line.
type pricingRequestCache struct {
	mu            sync.Mutex
	priceLists    map[string]types.PriceList
	priceListsRaw map[string]map[string]any
	priceListsSet bool
	entities      map[string]map[string]any
	// customerRows holds a customer's active contracts and memberships, by
	// entity, tenant, company and customer.
	customerRows map[string][]map[string]any
	// minPrices holds each answer of the minimum-price rule by its exact inputs.
	minPrices map[minPriceCheckInput]minPriceVerdict
	// membershipRules holds the tier rule's answer by customer, tier and days
	// since the membership ended.
	membershipRules map[string]membershiprule.Result
}

func (c *pricingRequestCache) membershipRule(key string) (membershiprule.Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rule, ok := c.membershipRules[key]
	return rule, ok
}

func (c *pricingRequestCache) storeMembershipRule(key string, rule membershiprule.Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.membershipRules == nil {
		c.membershipRules = map[string]membershiprule.Result{}
	}
	c.membershipRules[key] = rule
}

// minPriceCheckInput is everything the minimum-price rule is given. Two
// evaluations with the same input in one request have the same answer.
type minPriceCheckInput struct {
	productID string
	fieldMin  float64
	unitPrice float64
	quantity  float64
}

// minPriceVerdict returns the verdict already reached for this exact input in
// the request, if any. A request with no cache attached remembers nothing.
func (c *pricingRequestCache) minPriceVerdict(in minPriceCheckInput) (minPriceVerdict, bool) {
	if c == nil {
		return minPriceVerdict{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	verdict, ok := c.minPrices[in]
	return verdict, ok
}

func (c *pricingRequestCache) storeMinPriceVerdict(in minPriceCheckInput, verdict minPriceVerdict) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.minPrices == nil {
		c.minPrices = make(map[minPriceCheckInput]minPriceVerdict)
	}
	c.minPrices[in] = verdict
}

func withPricingRequestCache(ctx context.Context) context.Context {
	if ctx.Value(pricingRequestCacheKey{}) != nil {
		return ctx
	}
	return context.WithValue(ctx, pricingRequestCacheKey{}, &pricingRequestCache{
		entities: make(map[string]map[string]any),
	})
}

func pricingRequestCacheFrom(ctx context.Context) *pricingRequestCache {
	cache, _ := ctx.Value(pricingRequestCacheKey{}).(*pricingRequestCache)
	if cache == nil {
		return &pricingRequestCache{entities: map[string]map[string]any{}}
	}
	return cache
}

func (c *pricingRequestCache) activePriceLists() (map[string]types.PriceList, map[string]map[string]any, bool) {
	if c == nil {
		return nil, nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.priceListsSet {
		return nil, nil, false
	}
	return c.priceLists, c.priceListsRaw, true
}

func (c *pricingRequestCache) storeActivePriceLists(
	lists map[string]types.PriceList,
	raw map[string]map[string]any,
) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.priceLists = lists
	c.priceListsRaw = raw
	c.priceListsSet = true
}

func (c *pricingRequestCache) entity(key string) (map[string]any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	row, ok := c.entities[key]
	return row, ok
}

func (c *pricingRequestCache) storeEntity(key string, row map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entities == nil {
		c.entities = map[string]map[string]any{}
	}
	c.entities[key] = row
}

// cachedRow returns the request's copy of a row, loading it on first use.
// Cached rows are shared: callers read them and never change them.
func cachedRow(ctx context.Context, entity, id string, load func() (map[string]any, error)) (map[string]any, error) {
	cache := pricingRequestCacheFrom(ctx)
	key := entity + ":" + id
	if row, ok := cache.entity(key); ok {
		return row, nil
	}
	row, err := load()
	if err != nil {
		return nil, err
	}
	cache.storeEntity(key, row)
	return row, nil
}

// cachedCustomerRows returns the request's copy of a customer's rows of entity
// (contracts, memberships), loading them on first use. A failed load is not
// remembered: the next line asks again.
func cachedCustomerRows(ctx context.Context, entity, tenantID, companyID, customerID string, load func() ([]map[string]any, error)) ([]map[string]any, error) {
	cache := pricingRequestCacheFrom(ctx)
	key := strings.Join([]string{entity, tenantID, companyID, customerID}, "\x00")
	cache.mu.Lock()
	rows, ok := cache.customerRows[key]
	cache.mu.Unlock()
	if ok {
		return rows, nil
	}
	rows, err := load()
	if err != nil {
		return nil, err
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.customerRows == nil {
		cache.customerRows = map[string][]map[string]any{}
	}
	cache.customerRows[key] = rows
	return rows, nil
}

// companyCachingCRUD reads the company through the request's cache: its time
// zone and currency are asked for on every line a customer has a discount on.
type companyCachingCRUD struct{ plugincaps.CRUDPort }

func (c companyCachingCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	load := func() (map[string]any, error) { return c.CRUDPort.Get(ctx, entity, id) }
	if entity != "Company" {
		return load()
	}
	return cachedRow(ctx, entity, id, load)
}

// cachePricingCatalogRows hands the request's cache the catalog rows a caller
// already loaded in one query (the lines' products or variants), so pricing
// each line does not read its product again.
func cachePricingCatalogRows(ctx context.Context, entity string, rows []map[string]any) {
	cache, _ := ctx.Value(pricingRequestCacheKey{}).(*pricingRequestCache)
	if cache == nil {
		return
	}
	for _, row := range rows {
		if id := crud.Stringify(row["id"]); id != "" {
			cache.storeEntity(entity+":"+id, row)
		}
	}
}

func (e *PricingEngine) getCachedEntity(ctx context.Context, entity, id string) (map[string]any, error) {
	return cachedRow(ctx, entity, id, func() (map[string]any, error) { return e.repo.Get(ctx, entity, id) })
}

// productRecord and variantRecord are the catalog rows of a priced line.
func (e *PricingEngine) productRecord(ctx context.Context, id string) (map[string]any, error) {
	return cachedRow(ctx, "Product", id, func() (map[string]any, error) { return e.catalogLookup.GetProductRecord(ctx, id) })
}

func (e *PricingEngine) variantRecord(ctx context.Context, id string) (map[string]any, error) {
	return cachedRow(ctx, "ProductVariant", id, func() (map[string]any, error) { return e.catalogLookup.GetVariantRecord(ctx, id) })
}

// companyNow is the time a cart is priced at (sellingTime) in the company's
// timezone (UTC when it has none). Price list windows are whole days there;
// priceListEffective reads the zone from this value.
func (e *PricingEngine) companyNow(ctx context.Context, companyID string) time.Time {
	now := sellingTime(ctx)
	if e.repo == nil || strings.TrimSpace(companyID) == "" {
		return now.UTC()
	}
	company, err := e.getCachedEntity(ctx, "Company", companyID)
	if err != nil || company == nil {
		return now.UTC()
	}
	return now.In(validitywindow.Location(crud.Stringify(company["timezone"])))
}
