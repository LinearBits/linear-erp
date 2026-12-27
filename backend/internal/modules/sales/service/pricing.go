package service

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PricingEngine resolves product prices from price lists.
type PricingEngine struct {
	repo           plugincaps.CRUDPort
	customerLookup plugincaps.CustomerLookupPort
	catalogLookup  plugincaps.CatalogLookupPort
}

func NewPricingEngine(repo plugincaps.CRUDPort, customerLookup plugincaps.CustomerLookupPort, catalogLookup plugincaps.CatalogLookupPort) *PricingEngine {
	return &PricingEngine{repo: repo, customerLookup: customerLookup, catalogLookup: catalogLookup}
}

// ResolvePrice determines the final price for a product.
func (e *PricingEngine) ResolvePrice(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ResolvePrice")
	defer span.End()
	return e.ResolvePriceWithPrefetch(ctx, req, bulkPricePrefetch{})
}

// ResolvePriceWithPrefetch resolves price using optional prefetched entity rows.
func (e *PricingEngine) ResolvePriceWithPrefetch(
	ctx context.Context,
	req types.ResolvePriceRequest,
	pf bulkPricePrefetch,
) (*types.ResolvePriceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ResolvePrice")
	defer span.End()
	ctx = withPricingRequestCache(ctx)
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	productID := req.ProductID
	if productID == "" {
		return nil, apperr.Validation("product_id is required")
	}

	customerID := req.CustomerID
	customerGroupID := req.CustomerGroupID
	customerPriceListID := strings.TrimSpace(req.PriceListID)
	quantity := req.Quantity
	if quantity <= 0 {
		return nil, apperr.Validation("quantity must be greater than 0")
	}

	rawProduct := pf.products[productID]
	if rawProduct == nil {
		var getErr error
		rawProduct, getErr = e.productRecord(ctx, productID)
		if getErr != nil {
			return nil, apperr.NotFound("product", productID)
		}
	}
	product, err := conv.ToStructResult[types.Product](rawProduct)
	if err != nil {
		return nil, fmt.Errorf("failed to map product: %w", err)
	}

	var variantPtr *types.ProductVariant
	if req.VariantID != "" {
		rawVariant := pf.variants[req.VariantID]
		if rawVariant == nil {
			if fetched, vErr := e.variantRecord(ctx, req.VariantID); vErr == nil {
				rawVariant = fetched
			}
		}
		// A variant that does not exist, or is another product's, is not
		// priced as the bare product: the caller named the wrong thing.
		if rawVariant == nil || strings.TrimSpace(conv.AsString(rawVariant["product_id"])) != productID {
			return nil, apperr.NotFound("product_variant", req.VariantID)
		}
		variant, vMapErr := conv.ToStructResult[types.ProductVariant](rawVariant)
		if vMapErr != nil {
			return nil, fmt.Errorf("failed to map product variant: %w", vMapErr)
		}
		variantPtr = &variant
	}

	catalogUnit := catalogLineUnitPriceTyped(&product, variantPtr, quantity)
	basePrice := catalogUnit
	priceSource := catalogPriceSource(&product, variantPtr, catalogUnit)

	// The customer fills in whichever of its group and price list the request
	// left out.
	if customerID != "" && (customerGroupID == "" || customerPriceListID == "") {
		// The prefetched customer is one request-level customer: a line for
		// another customer reads its own.
		var custRaw map[string]any
		if pf.customer != nil && conv.AsString(pf.customer["id"]) == customerID {
			custRaw = pf.customer
		}
		if custRaw == nil {
			custRaw = e.customerPricingRecord(ctx, customerID)
		}
		if custRaw != nil {
			groupID, priceListID := customerPricingFields(custRaw)
			if customerGroupID == "" {
				customerGroupID = groupID
			}
			if customerPriceListID == "" {
				customerPriceListID = priceListID
			}
		}
	}

	now := e.companyNow(ctx, resolved.CompanyID)
	resolvedPrice := basePrice

	listCtx := priceListResolveContext{
		CustomerGroupID:     customerGroupID,
		CustomerPriceListID: customerPriceListID,
		ActivePriceListID:   req.ActivePriceListID,
		DefaultPriceListID:  req.DefaultPriceListID,
		Region:              strings.TrimSpace(req.Region),
		Channel:             strings.TrimSpace(req.Channel),
		FilterMode:          strings.ToLower(strings.TrimSpace(req.PriceListFilterMode)),
		AllowedPriceListIDs: stringSliceFromAny(req.AllowedPriceListIDs),
		VariantID:           strings.TrimSpace(req.VariantID),
		Quantity:            quantity,
	}
	activePriceLists, rawByID, err := e.loadActivePriceListData(ctx, resolved.TenantID, resolved.CompanyID, now)
	if err != nil {
		return nil, err
	}
	if price, source, found := e.findPriceListPriceWithData(productID, listCtx, now, activePriceLists, rawByID); found {
		resolvedPrice = price
		priceSource = source
	}

	if qtyPrice, found := e.findQuantityBreakPriceWithData(productID, quantity, listCtx, now, activePriceLists, rawByID); found {
		if qtyPrice < resolvedPrice {
			resolvedPrice = qtyPrice
			priceSource = "quantity_break"
		}
	}

	if customerID != "" {
		if price, source, used := e.standingDiscount(ctx, resolved.TenantID, resolved.CompanyID, customerID, customerGroupID, resolvedPrice, now); used {
			resolvedPrice, priceSource = price, source
		}
	}

	// A price list, a quantity break or a customer discount does not take the
	// price under the product's own minimum (the floor the till and an order
	// confirmation enforce): quoted lower, every such sale asked for a
	// manager's approval with no discount given by hand. A product whose
	// catalog price is already under its minimum is left as it is.
	if resolvedPrice < basePrice {
		if floor := minPriceFloor(ctx, productID, conv.ToFloat64(rawProduct["min_price"]), resolvedPrice, quantity); floor > 0 && resolvedPrice < floor && floor <= basePrice {
			resolvedPrice = floor
			priceSource = "min_price"
		}
	}

	return &types.ResolvePriceResponse{
		ProductID:   productID,
		VariantID:   req.VariantID,
		BasePrice:   decimal.NewFromFloat(basePrice),
		FinalPrice:  decimal.NewFromFloat(resolvedPrice),
		PriceSource: priceSource,
		Quantity:    quantity,
		LineTotal:   decimal.NewFromFloat(resolvedPrice * quantity),
	}, nil
}

// customerPricingRow is what pricing reads of a customer: its group and its
// own price list.
func customerPricingRow(info *plugincaps.CustomerInfo) map[string]any {
	return map[string]any{
		"id":                info.CustomerID,
		"customer_group_id": info.CustomerGroupID,
		"price_list_id":     info.PriceListID,
	}
}

// customerPricingRecord is the customer's group and price list, read once per
// request; nil when the customer cannot be read.
func (e *PricingEngine) customerPricingRecord(ctx context.Context, customerID string) map[string]any {
	row, err := cachedRow(ctx, "CustomerPricing", customerID, func() (map[string]any, error) {
		info, err := e.customerLookup.GetCustomer(ctx, customerID)
		if err != nil || info == nil {
			return nil, err
		}
		return customerPricingRow(info), nil
	})
	if err != nil {
		return nil
	}
	return row
}

// loadActivePriceListData reads the tenant's active, effective price lists.
// A failed read is an error: pricing a line at its base price because the
// lists could not be read would charge the wrong price.
func (e *PricingEngine) loadActivePriceListData(
	ctx context.Context,
	tenantID, companyID string,
	now time.Time,
) (map[string]types.PriceList, map[string]map[string]any, error) {
	if lists, raw, ok := pricingRequestCacheFrom(ctx).activePriceLists(); ok {
		return lists, raw, nil
	}
	filters := map[string]any{
		"tenant_id":    tenantID,
		"status":       "active",
		"__skip_total": true,
	}
	// A price list belongs to one company: a context without a company (a
	// background job) must not price from every company's lists.
	if companyID != "" {
		filters["company_id"] = companyID
	}
	var priceLists []map[string]any
	batch := int32(pagination.InternalScanBatch)
	var offset int32
	for {
		page, _, err := e.repo.List(ctx, "PriceList", filters, batch, offset)
		if err != nil {
			return nil, nil, fmt.Errorf("load price lists: %w", err)
		}
		priceLists = append(priceLists, page...)
		if len(page) < int(batch) {
			break
		}
		offset += batch
	}
	if len(priceLists) == 0 {
		pricingRequestCacheFrom(ctx).storeActivePriceLists(nil, nil)
		return nil, nil, nil
	}

	activePriceLists := make(map[string]types.PriceList)
	rawByID := make(map[string]map[string]any)
	for _, rawPl := range priceLists {
		pl, err := conv.ToStructResult[types.PriceList](rawPl)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.pricing.price_list_decode_failed", logging.ErrorAttr(err), slog.String("price_list_id", conv.AsString(rawPl["id"])))
			continue
		}
		if !priceListSellable(rawPl, pl, now) {
			continue
		}
		activePriceLists[pl.ID] = pl
		if m := parseJSONObj(rawPl); m != nil {
			rawByID[pl.ID] = m
		}
	}
	pricingRequestCacheFrom(ctx).storeActivePriceLists(activePriceLists, rawByID)
	return activePriceLists, rawByID, nil
}

func (e *PricingEngine) findPriceListPrice(
	ctx context.Context,
	tenantID, productID string,
	listCtx priceListResolveContext,
	now time.Time,
) (float64, string, bool, error) {
	activePriceLists, rawByID, err := e.loadActivePriceListData(ctx, tenantID, tenant.FromContext(ctx).CompanyID, now)
	if err != nil {
		return 0, "", false, err
	}
	price, source, ok := e.findPriceListPriceWithData(productID, listCtx, now, activePriceLists, rawByID)
	return price, source, ok, nil
}

func (e *PricingEngine) findPriceListPriceWithData(
	productID string,
	listCtx priceListResolveContext,
	now time.Time,
	activePriceLists map[string]types.PriceList,
	rawByID map[string]map[string]any,
) (float64, string, bool) {
	if listCtx.ActivePriceListID != nil && *listCtx.ActivePriceListID == "" {
		return 0, "", false
	}

	if len(activePriceLists) == 0 {
		return 0, "", false
	}

	candidates := buildPriceListCandidates(activePriceLists, rawByID, listCtx, now)
	if len(candidates) == 0 {
		return 0, "", false
	}

	itemsByList := priceListItemsForProduct(rawByID, productID, listCtx.VariantID, listCtx.Quantity)
	if len(itemsByList) == 0 {
		return 0, "", false
	}

	for _, candidate := range candidates {
		item, ok := itemsByList[candidate.id]
		if !ok {
			continue
		}
		source := fmt.Sprintf("price_list:%s", candidate.name)
		return item.Price.InexactFloat64(), source, true
	}

	return 0, "", false
}

func (e *PricingEngine) findQuantityBreakPrice(
	ctx context.Context,
	tenantID, productID string,
	quantity float64,
	listCtx priceListResolveContext,
	now time.Time,
) (float64, bool, error) {
	activePriceLists, rawByID, err := e.loadActivePriceListData(ctx, tenantID, tenant.FromContext(ctx).CompanyID, now)
	if err != nil {
		return 0, false, err
	}
	price, ok := e.findQuantityBreakPriceWithData(productID, quantity, listCtx, now, activePriceLists, rawByID)
	return price, ok, nil
}

func (e *PricingEngine) findQuantityBreakPriceWithData(
	productID string,
	quantity float64,
	listCtx priceListResolveContext,
	now time.Time,
	activePriceLists map[string]types.PriceList,
	rawByID map[string]map[string]any,
) (float64, bool) {
	if len(activePriceLists) == 0 {
		return 0, false
	}

	candidates := buildPriceListCandidates(activePriceLists, rawByID, listCtx, now)
	if len(candidates) == 0 {
		return 0, false
	}

	// Breaks come from the list that prices the product at this quantity
	// (the first candidate with a price or a break for it), never from a
	// lower list the customer's own list outranks.
	for _, candidate := range candidates {
		raw, ok := rawByID[candidate.id]
		if !ok {
			continue
		}
		line := priceListLineFor(raw, productID, listCtx.VariantID)
		if line == nil {
			continue
		}
		price, breakOK := bestQuantityBreakPrice(quantityBreaksForPriceList(raw, productID, listCtx.VariantID), quantity)
		if breakOK {
			return price, true
		}
		if _, flatOK := priceListLinePrice(line, quantity); flatOK {
			return 0, false
		}
	}

	return 0, false
}

// firstActiveCustomerRow is the customer's first active row of entity that
// usable accepts (any active row when usable is nil).
func (e *PricingEngine) firstActiveCustomerRow(
	ctx context.Context,
	entity, tenantID, companyID, customerID string,
	usable func(map[string]any) bool,
) (map[string]any, bool) {
	if customerID == "" {
		return nil, false
	}
	rows, err := cachedCustomerRows(ctx, entity, tenantID, companyID, customerID, func() ([]map[string]any, error) {
		res := pagination.Resolve(1, 5)
		rows, _, err := e.repo.List(ctx, entity, activeCustomerFilters(tenantID, companyID, customerID), res.Size, res.Offset)
		return rows, err
	})
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.pricing.customer_tier_lookup_failed", logging.ErrorAttr(err), slog.String("entity", entity), slog.String("customer_id", customerID))
		}
		return nil, false
	}
	for _, row := range rows {
		if usable == nil || usable(row) {
			return row, true
		}
	}
	return nil, false
}

// membershipEnded is how many days ago a membership ended, 0 while it runs:
// expires_at is a whole day in the company's timezone (validitywindow), and a
// membership without one does not end. known is false for an end nobody can
// read. Nothing moves a lapsed member out of active at once.
func (e *PricingEngine) membershipEnded(ctx context.Context, companyID string, member map[string]any, now time.Time) (days int, known bool) {
	raw := strings.TrimSpace(conv.AsString(member["expires_at"]))
	if raw == "" {
		return 0, true
	}
	loc := companyLocation(ctx, e.repo, companyID)
	end, err := validitywindow.ParseBound(raw, loc, true)
	if err != nil || !now.After(end) {
		return 0, err == nil
	}
	return max(1, int(companyday.Date(now, loc).Sub(companyday.Date(end, loc)).Hours()/24)), true
}

// standingDiscount takes off what the customer always gets: the trade tier
// decides, else the membership, else the customer group. The price is rounded
// to the company's minor units.
func (e *PricingEngine) standingDiscount(
	ctx context.Context,
	tenantID, companyID, customerID, groupID string,
	price float64,
	now time.Time,
) (discounted float64, source string, used bool) {
	if discounted, used = e.applyB2BTierDiscount(ctx, tenantID, companyID, customerID, price, now); used {
		source = "b2b_tier"
	} else if discounted, used = e.applyMembershipTierDiscount(ctx, tenantID, companyID, customerID, price, now); used {
		source = "membership_tier"
	} else if discounted, used = e.applyCustomerGroupDiscount(ctx, groupID, price); used {
		source = "customer_group"
	} else {
		return price, "", false
	}
	return roundDiscountedPrice(ctx, e.repo, companyID, discounted), source, true
}

func (e *PricingEngine) applyB2BTierDiscount(
	ctx context.Context,
	tenantID, companyID, customerID string,
	basePrice float64,
	now time.Time,
) (float64, bool) {
	if basePrice <= 0 {
		return basePrice, false
	}
	contract, ok := currentB2BContract(ctx, e.repo, tenantID, companyID, customerID, now)
	if !ok {
		return basePrice, false
	}
	tierID := conv.AsString(contract["tier_id"])
	if tierID == "" {
		return basePrice, false
	}
	tierRaw, err := e.getCachedEntity(ctx, "B2bTier", tierID)
	if err != nil || !usableB2BTier(tierRaw) {
		return basePrice, false
	}
	discountPct := conv.ToFloat64(tierRaw["discount_percent"])
	return percentDiscountedPrice(basePrice, discountPct)
}

// applyMembershipTierDiscount applies the discount of the customer's membership
// (membershipDiscountPct). Skipped when B2B already adjusted the price.
func (e *PricingEngine) applyMembershipTierDiscount(
	ctx context.Context,
	tenantID, companyID, customerID string,
	basePrice float64,
	now time.Time,
) (float64, bool) {
	if basePrice <= 0 {
		return basePrice, false
	}
	return percentDiscountedPrice(basePrice, e.membershipDiscountPct(ctx, tenantID, companyID, customerID, now))
}

// membershipDiscountPct is the tier's discount for an active Member linked to
// the customer: MembershipTier.discount_percent, or what the company's own
// membership tier rule gives that tier. A membership that ended counts in the
// days of grace of that rule, when the customer has none that runs. 0 without
// one.
func (e *PricingEngine) membershipDiscountPct(ctx context.Context, tenantID, companyID, customerID string, now time.Time) float64 {
	if e.repo == nil {
		return 0
	}
	percent := 0.0
	found := func(ended bool) bool {
		_, ok := e.firstActiveCustomerRow(ctx, "Member", tenantID, companyID, customerID, func(member map[string]any) bool {
			days, known := e.membershipEnded(ctx, companyID, member, now)
			if !known || ended != (days > 0) {
				return false
			}
			covered := false
			percent, covered = e.membershipBenefit(ctx, customerID, member, days)
			return covered
		})
		return ok
	}
	if found(false) || membershiprule.Own(ctx) && found(true) {
		return percent
	}
	return 0
}

// membershipBenefit is the discount of a member whose membership ended days ago
// (0: it runs), and whether it still counts. One that runs counts without a
// tier in use too: it gives nothing then.
func (e *PricingEngine) membershipBenefit(ctx context.Context, customerID string, member map[string]any, days int) (percent float64, counts bool) {
	tierID := membershipTierID(member)
	if tierID == "" {
		return 0, days == 0
	}
	tier, err := e.getCachedEntity(ctx, "MembershipTier", tierID)
	if err != nil || tier == nil || conv.ToBool(tier["archived"]) {
		return 0, days == 0
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(tier["status"]))); status != "" && status != "active" {
		return 0, days == 0
	}
	rule := e.membershipRule(ctx, customerID, tier, days)
	return rule.Discount(tier), days == 0 || rule.Covers(days)
}

// membershipRule asks the company's own tier rule about a customer once per
// request: every line of a cart has the same answer.
func (e *PricingEngine) membershipRule(ctx context.Context, customerID string, tier map[string]any, daysExpired int) membershiprule.Result {
	cache := pricingRequestCacheFrom(ctx)
	key := customerID + "\x00" + conv.AsString(tier["id"]) + "\x00" + strconv.Itoa(daysExpired)
	if rule, ok := cache.membershipRule(key); ok {
		return rule
	}
	customer, err := e.getCachedEntity(ctx, "Customer", customerID)
	if err != nil {
		return membershiprule.Result{}
	}
	rule := membershiprule.Evaluate(ctx, membershiprule.InputFor(customer, tier, daysExpired))
	cache.storeMembershipRule(key, rule)
	return rule
}

// applyCustomerGroupDiscount applies the customer's group discount
// (CustomerGroup.discount_percentage) of an active group. A B2B tier or a
// membership tier, when the customer has one, decides instead.
func (e *PricingEngine) applyCustomerGroupDiscount(ctx context.Context, groupID string, basePrice float64) (float64, bool) {
	if basePrice <= 0 || e.repo == nil || strings.TrimSpace(groupID) == "" {
		return basePrice, false
	}
	group, err := e.getCachedEntity(ctx, "CustomerGroup", groupID)
	if err != nil || group == nil || conv.ToBool(group["archived"]) {
		return basePrice, false
	}
	if active, ok := group["is_active"].(bool); ok && !active {
		return basePrice, false
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(group["status"]))); status != "" && status != "active" {
		return basePrice, false
	}
	return percentDiscountedPrice(basePrice, conv.ToFloat64(group["discount_percentage"]))
}
