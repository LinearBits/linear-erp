package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// saleReconcileLine is one valid sale line priced by the server.
type saleReconcileLine struct {
	itemIdx    int
	product    *types.Product
	variant    *types.ProductVariant
	qty        float64
	unit       float64
	gross      float64
	clientDisc float64
}

// reconcileSaleTotals prices every line from the catalog and books the sale
// at the server's figures, computed with the one rule the POS computes them
// with (posCartTotals.ts), in minor units of the company currency:
//
//   - each line is quantity × catalog price, rounded; the subtotal is their sum;
//   - the discount is split over the lines (allocateSaleLineDiscounts);
//   - each line's tax is taxed on its net and rounded on its own, added on top
//     of the net or, when the company's prices include tax, backed out of it;
//     the sale tax is the sum of the line taxes;
//   - a service charge on the sale's order type (serviceChargeFor) is one more
//     line, on the goods after their discounts; it is part of the subtotal the
//     sale is booked at, not of the one the client sends;
//   - the total is the subtotal less the discount, plus the tax unless prices
//     include it.
//
// A client subtotal or total that differs from the server's is a real
// mismatch (a price, rate or setting the terminal has wrong) and is refused;
// the client's tax figure is not compared, the server's is booked. It also
// verifies claimed promotions and the discount authority, rebuilds the
// persisted sale lines, and caches products for processSaleItems.
func (s *DefaultService) reconcileSaleTotals(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
) (saleParams, error) {
	if len(p.Items) == 0 {
		return p, apperr.Validation("sale must include at least one item")
	}
	// One cache for the sale's lines: the price lists, the company and the
	// products loaded below are read once, not once per line.
	ctx = withSoldAt(withPricingRequestCache(ctx), p.QueuedAt)
	hasCustom := false
	for i, item := range p.Items {
		if !(item.Quantity > 0) || math.IsInf(item.Quantity, 0) {
			return p, apperr.Validation(fmt.Sprintf("line %d needs a positive finite quantity", i+1))
		}
		if item.IsCustom {
			if err := validateCustomSaleItem(i, item); err != nil {
				return p, err
			}
			hasCustom = true
			continue
		}
		if strings.TrimSpace(item.ProductID) == "" {
			return p, apperr.Validation(fmt.Sprintf("line %d needs product_id", i+1))
		}
	}
	p, err := s.resolveSalePricing(ctx, p)
	if err != nil {
		return p, err
	}
	decimals := money.Decimals(p.Currency)
	if p, err = s.resolveGiftCardSaleLines(ctx, repo, p); err != nil {
		return p, err
	}
	var customProductID string
	if hasCustom {
		customProductID, err = s.systemCustomItemProductID(ctx, repo, p.TenantID, p.CompanyID)
		if err != nil {
			return p, err
		}
		itemsCopy := append([]types.ProcessSaleItem(nil), p.Items...)
		for i := range itemsCopy {
			if itemsCopy[i].IsCustom {
				itemsCopy[i].ProductID = customProductID
				itemsCopy[i].ProductName = strings.TrimSpace(itemsCopy[i].ProductName)
			}
		}
		p.Items = itemsCopy
	}
	productIDs := make(map[string]struct{})
	variantIDs := make(map[string]struct{})
	noVariantProductIDs := make(map[string]struct{})
	for _, item := range p.Items {
		if item.IsCustom {
			continue
		}
		productIDs[item.ProductID] = struct{}{}
		if item.VariantID != "" {
			variantIDs[item.VariantID] = struct{}{}
		} else {
			noVariantProductIDs[item.ProductID] = struct{}{}
		}
	}
	ProductByID, taxProfiles, unsellableProducts, err := s.loadProductsByIDs(ctx, p.TenantID, p.CompanyID, productIDs)
	if err != nil {
		return p, err
	}
	if ProductByID == nil {
		ProductByID = make(map[string]*types.Product)
	}
	if taxProfiles == nil {
		taxProfiles = make(map[string]docpricing.TaxSettings)
	}
	if unsellableProducts == nil {
		unsellableProducts = make(map[string]string)
	}
	if hasCustom {
		ProductByID[customProductID] = &types.Product{
			BaseModel:   types.BaseModel{ID: customProductID, TenantID: p.TenantID, CompanyID: p.CompanyID},
			Name:        "Custom item",
			SKU:         systemCustomItemSKU,
			ProductType: "service",
		}
	}

	variantByID, variantTaxProfiles, unsellableVariants, err := s.loadVariantsByIDs(ctx, variantIDs)
	if err != nil {
		return p, err
	}
	withVariants, err := s.productsWithVariants(ctx, p.TenantID, p.CompanyID, noVariantProductIDs)
	if err != nil {
		return p, err
	}

	queued := &queuedPrices{svc: s, repo: repo, p: p}
	var subtotalMinor int64
	lines := make([]saleReconcileLine, 0, len(p.Items))
	for idx, item := range p.Items {
		pRow, ok := ProductByID[item.ProductID]
		if !ok {
			return p, apperr.Validation("unknown or inaccessible product for sale: " + item.ProductID)
		}
		// Gift cards are sold through their own flow, often kept off the till's grid.
		if why := unsellableProducts[item.ProductID]; why != "" && !(why == unsellableNotAtTill && isGiftCardProduct(pRow)) {
			return p, apperr.Validation(pRow.Name + " " + why + " and cannot be sold").
				WithDetails(map[string]any{"reason": "product_not_sellable", "product_id": item.ProductID})
		}
		if why := unsellableVariants[item.VariantID]; item.VariantID != "" && why != "" {
			return p, apperr.Validation(pRow.Name + ": the variant " + why + " and cannot be sold").
				WithDetails(map[string]any{"reason": "product_not_sellable", "product_id": item.ProductID, "variant_id": item.VariantID})
		}
		var vRow *types.ProductVariant
		if _, has := withVariants[item.ProductID]; has && item.VariantID == "" {
			// Stock of a product with variants is held per variant.
			return p, apperr.Validation("product " + pRow.Name + " has variants: choose the variant")
		}
		if item.VariantID != "" {
			resolved, vok := variantByID[item.VariantID]
			if !vok || resolved.ProductID != item.ProductID {
				return p, apperr.Validation("unknown or inaccessible product variant: " + item.VariantID)
			}
			vRow = resolved
		}
		var catalogUnit float64
		if item.IsCustom {
			catalogUnit = money.Round(item.UnitPrice.InexactFloat64(), decimals)
		} else {
			catalogUnit, err = s.saleLineUnitPrice(ctx, p, item)
			if err != nil {
				return p, err
			}
			if item.IsGiftCard && isGiftCardProduct(pRow) && pRow.Price <= 0 {
				// Open-value gift card: the line carries the amount loaded.
				unit, gerr := giftCardLineUnit(p, item)
				if gerr != nil {
					return p, gerr
				}
				catalogUnit = unit
			} else if item.OpenPrice && catalogUnit <= 0 && item.UnitPrice.IsPositive() {
				// Open-price SKU: only a line the catalog prices at nothing (after
				// variant, price list and package) takes the cashier's price; the
				// product's min_price floor still applies below.
				catalogUnit = item.UnitPrice.InexactFloat64()
			}
			var modifiers float64
			if len(item.ModifierOptionIDs) > 0 {
				delta, merr := s.resolveSaleModifierDelta(ctx, repo, p.TenantID, p.CompanyID, item.ModifierOptionIDs, decimals)
				if merr != nil {
					return p, merr
				}
				modifiers = delta
				catalogUnit = money.Round(catalogUnit+delta, decimals)
			}
			if catalogUnit, err = queued.price(ctx, item, pRow, vRow, catalogUnit, modifiers, decimals); err != nil {
				return p, err
			}
		}
		if math.IsNaN(catalogUnit) || math.IsInf(catalogUnit, 0) || catalogUnit < 0 {
			return p, apperr.Validation("invalid catalog price for product: " + item.ProductID)
		}
		// Each line is priced in minor units, so the lines add up to the subtotal.
		gross := money.Round(item.Quantity*catalogUnit, decimals)
		grossMinor, ok := money.ToMinorChecked(gross, decimals)
		if !ok || grossMinor < 0 || grossMinor > math.MaxInt64-subtotalMinor {
			return p, apperr.Validation("sale subtotal exceeds the supported range")
		}
		subtotalMinor += grossMinor
		lines = append(lines, saleReconcileLine{
			itemIdx:    idx,
			product:    pRow,
			variant:    vRow,
			qty:        item.Quantity,
			unit:       catalogUnit,
			gross:      gross,
			clientDisc: item.DiscountTotal.InexactFloat64(),
		})
	}

	serverSubtotal := money.FromMinor(subtotalMinor, decimals)
	clientSubtotalMinor, ok := money.ToMinorChecked(p.Subtotal.InexactFloat64(), decimals)
	if !ok {
		return p, apperr.Validation("sale subtotal exceeds the supported range")
	}
	if clientSubtotalMinor != subtotalMinor {
		// A price changed after the cart was rung up (or the till priced from
		// a stale catalog): the reason lets the till reprice the cart and say
		// so, instead of showing this sentence to a cashier.
		return p, apperr.Validation(fmt.Sprintf("Subtotal does not match catalog (client %s vs server %s)",
			p.Subtotal.StringFixed(int32(decimals)), decimal.NewFromFloat(serverSubtotal).StringFixed(int32(decimals)))).
			WithDetails(map[string]any{"reason": "catalog_price_changed"})
	}
	if _, ok := money.ToMinorChecked(p.Discount.InexactFloat64(), decimals); !ok {
		return p, apperr.Validation("sale discount exceeds the supported range")
	}
	p.Discount = decimal.NewFromFloat(saleRound(p, p.Discount.InexactFloat64()))
	discountMinor, ok := money.ToMinorChecked(p.Discount.InexactFloat64(), decimals)
	if !ok || discountMinor < 0 {
		return p, apperr.Validation("sale discount exceeds the supported range")
	}

	gross := make([]float64, len(lines))
	clientDisc := make([]float64, len(lines))
	var clientLineDiscounts, discountableGross float64
	for i, line := range lines {
		if isGiftCardProduct(line.product) {
			// Gift card value is loaded in full; discounts apply to goods only.
			continue
		}
		gross[i] = line.gross
		discountableGross += line.gross
		clientDisc[i] = line.clientDisc
		if line.clientDisc > 0 {
			clientLineDiscounts += line.clientDisc
		}
	}
	discountableMinor, ok := money.ToMinorChecked(discountableGross, decimals)
	if !ok {
		return p, apperr.Validation("sale discountable subtotal exceeds the supported range")
	}
	if discountMinor > subtotalMinor || discountMinor > discountableMinor {
		return p, apperr.Validation("the discount is larger than the discountable items; gift card value cannot be discounted")
	}

	SaleItems := make([]types.SaleItem, len(lines))
	for i, line := range lines {
		itemName := line.product.Name
		if p.Items[line.itemIdx].IsCustom && strings.TrimSpace(p.Items[line.itemIdx].ProductName) != "" {
			itemName = strings.TrimSpace(p.Items[line.itemIdx].ProductName)
		}
		SaleItems[i] = types.SaleItem{
			BaseModel: types.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  p.TenantID,
				CompanyID: p.CompanyID,
				CreatedAt: p.Now,
				UpdatedAt: p.Now,
			},
			SaleID:           p.SaleID,
			ProductID:        p.Items[line.itemIdx].ProductID,
			ProductVariantID: p.Items[line.itemIdx].VariantID,
			ItemName:         itemName,
			Quantity:         line.qty,
			UnitPrice:        line.unit,
		}
	}

	verifiedPromo, verifiedPromos, promoLines, err := s.verifySaleAppliedPromotions(ctx, repo, p, SaleItems)
	if err != nil {
		return p, err
	}
	lineDiscounts := allocateSaleLineDiscounts(gross, clientDisc, promoLines, p.Discount.InexactFloat64(), decimals)

	// The client-supplied discount is capped by the caller's role limit, but
	// the part covered by server-verified promotions is not a manual discount
	// and does not count against that cap.
	effectiveDiscount := math.Max(p.Discount.InexactFloat64(), clientLineDiscounts)
	// A coupon, like any discount, is judged on the goods: gift card value
	// neither meets its minimum order nor earns a percentage off.
	couponDiscount := s.verifiedSaleCouponDiscount(ctx, repo, p, saleRound(p, discountableGross), clientLineDiscounts, effectiveDiscount-verifiedPromo)
	p.CouponApplied = saleRound(p, couponDiscount)
	floorBreaches := saleLinesBelowMinPrice(ctx, p, lines, lineDiscounts)
	// A cashier's cap holds per line too: 20% off one item stays 20% however
	// large the rest of the cart is. A client line discount is the cashier's
	// own: promotions and the coupon are placed by the server, not in it.
	maxLinePct := maxManualLineDiscountPct(gross, clientDisc)
	// The cashier's cap is a share of the goods: gift card value in the same
	// cart must not dilute a discount's percentage.
	approvedBy, err := s.enforceSaleDiscountAuthority(ctx, saleRound(p, discountableGross), p, effectiveDiscount, verifiedPromo+couponDiscount, floorBreaches, maxLinePct)
	if err != nil {
		return p, err
	}
	p.ManualDiscount = saleRound(p, math.Max(0, effectiveDiscount-verifiedPromo-couponDiscount))
	p.DiscountApprovedBy = approvedBy

	charge, err := s.serviceChargeFor(ctx, repo, p, lines, lineDiscounts)
	if err != nil {
		return p, err
	}
	if charge != nil {
		p.Items = append(append([]types.ProcessSaleItem(nil), p.Items...), charge.item)
		lines = append(lines, charge.line)
		lineDiscounts = append(lineDiscounts, 0)
		SaleItems = append(SaleItems, charge.saleItem(p))
		ProductByID[charge.item.ProductID] = charge.line.product
		taxProfiles[charge.item.ProductID] = charge.tax
		subtotalMinor += saleMinor(p, charge.line.gross)
		serverSubtotal = money.FromMinor(subtotalMinor, decimals)
	}

	// A tax-exempt customer pays no tax on any line, as if every product
	// were exempt (docpricing.Pricing.TaxExempt for documents). An explicit
	// order-level tax-exempt override always requires a verified manager PIN.
	taxExempt, err := docpricing.CustomerTaxExempt(ctx, repo, p.CustomerID)
	if err != nil {
		return p, err
	}
	if p.TaxExemptOverride {
		overrideRec, oerr := s.consumeTaxExemptApproval(ctx, p)
		if oerr != nil {
			return p, oerr
		}
		p.TaxExemptRecord = overrideRec
		taxExempt = true
	}
	taxInputs := make([]plugincaps.LineTaxInput, len(lines))
	nets := make([]float64, len(lines))
	for i, line := range lines {
		nets[i] = saleRound(p, math.Max(0, line.gross-lineDiscounts[i]))
		settings := taxProfiles[line.product.ID]
		if line.variant != nil {
			if vs, ok := variantTaxProfiles[line.variant.ID]; ok {
				settings = vs
			}
		}
		taxInputs[i] = plugincaps.LineTaxInput{
			Net: nets[i], PriceIncludesTax: p.PricesIncludeTax, TaxRate: settings.Rate, TaxCategory: settings.Category,
		}
		srcItem := p.Items[line.itemIdx]
		if taxExempt || (srcItem.IsCustom && srcItem.Taxable != nil && !*srcItem.Taxable) {
			taxInputs[i].TaxRate, taxInputs[i].TaxCategory = nil, plugincaps.TaxCategoryExempt
		}
	}
	goodsMinor := subtotalMinor - discountMinor
	taxes, err := s.saleTaxAndTotal(ctx, p, taxInputs, goodsMinor, decimals)
	if err != nil {
		return p, err
	}

	// The sale is booked at the server's figures; the client's total (what
	// the terminal charged) has to be the same amount.
	clientTotalMinor, ok := money.ToMinorChecked(p.Total.InexactFloat64(), decimals)
	if !ok {
		return p, apperr.Validation("sale total exceeds the supported range")
	}
	// With tax in the prices the total is the same at any rate, so an offline
	// sale is told by the tax on its receipt.
	clientTaxMinor := saleMinor(p, p.Tax.InexactFloat64())
	paid := func(t saleTaxes) bool {
		return t.total == clientTotalMinor && (!p.PricesIncludeTax || t.taxMinor == clientTaxMinor)
	}
	if p.QueuedAt != nil && !taxExempt && !paid(taxes) {
		asPaid, err := s.taxesAsPaid(ctx, p, taxInputs, charge, goodsMinor, paid, decimals)
		if err != nil {
			return p, err
		}
		if asPaid != nil {
			taxes = *asPaid
		}
	}
	lineTaxes, computedTaxes := taxes.lines, taxes.computed
	serverTax, serverTotal := money.FromMinor(taxes.taxMinor, decimals), money.FromMinor(taxes.total, decimals)
	if clientTotalMinor != taxes.total {
		return p, apperr.Validation(fmt.Sprintf(
			"Total does not match the catalog, tax and discount (client %s vs server %s); refresh the terminal's prices and tax settings",
			p.Total.StringFixed(int32(decimals)), decimal.NewFromFloat(serverTotal).StringFixed(int32(decimals))))
	}

	if err := keepObjection(p.Objections, s.validatePOSCheckoutLogic(ctx, p)); err != nil {
		return p, err
	}

	if p, err = s.validateSaleAccountCredit(ctx, p); err != nil {
		return p, err
	}

	// Persist server figures: line discount/tax/total and the rule each line's
	// tax is attributed to (empty for a product-specific rate without a matching
	// company rule). A line total is before tax either way: with tax-inclusive
	// prices the line's tax is taken out of it.
	items := append([]types.ProcessSaleItem(nil), p.Items...)
	for i, line := range lines {
		lineTotal := nets[i]
		if p.PricesIncludeTax {
			lineTotal -= lineTaxes[i]
		}
		SaleItems[i].DiscountTotal = lineDiscounts[i]
		SaleItems[i].TaxTotal = lineTaxes[i]
		SaleItems[i].LineTotal = saleRound(p, lineTotal)

		// The sale's items JSON is what returns refund from (qty x unit_price), so
		// it carries the net price actually paid per unit, not a client figure.
		item := &items[line.itemIdx]
		if item.IsCustom {
			item.SKU = ""
		} else if product, ok := ProductByID[item.ProductID]; ok {
			item.ProductName, item.SKU, item.UnitOfMeasure = product.Name, product.SKU, product.UnitOfMeasure
		}
		item.VariantName = ""
		if variant, ok := variantByID[item.VariantID]; ok {
			item.VariantName = variant.Name
			if variant.SKU != "" {
				item.SKU = variant.SKU
			}
		}
		item.UnitPrice = decimal.NewFromFloat(SaleItems[i].LineTotal / line.qty).Round(4)
		item.DiscountTotal = decimal.NewFromFloat(lineDiscounts[i])
		item.TaxTotal = decimal.NewFromFloat(lineTaxes[i])
		item.LineTotal = decimal.NewFromFloat(SaleItems[i].LineTotal)
		item.TaxRate = computedTaxes[i].Rate
		item.Taxes = saleLineRuleTaxes(computedTaxes[i], lineTaxes[i], decimals)
	}

	p.Items = items
	p.AppliedPromos = verifiedPromos
	p.Subtotal = decimal.NewFromFloat(serverSubtotal)
	p.Tax = decimal.NewFromFloat(serverTax)
	p.Total = decimal.NewFromFloat(serverTotal)
	p.ProductByID = ProductByID
	p.SaleItems = SaleItems
	if p.Items, err = s.fillSaleBundles(ctx, p); err != nil {
		return p, err
	}
	queued.audit(ctx)

	return p, nil
}

// saleTaxAndTotal taxes each line on its own and adds the sale up:
// goodsMinor is the subtotal less the discount.
func (s *DefaultService) saleTaxAndTotal(
	ctx context.Context,
	p saleParams,
	lines []plugincaps.LineTaxInput,
	goodsMinor int64,
	decimals int,
) (saleTaxes, error) {
	computed, err := s.saleLineTaxes(ctx, lines)
	if err != nil {
		return saleTaxes{}, err
	}
	return addSaleTaxes(p, computed, goodsMinor, decimals)
}

// addSaleTaxes rounds each line's tax on its own to the currency's minor
// units: the sale tax is their sum, as the POS computes it.
func addSaleTaxes(p saleParams, computed []plugincaps.LineTax, goodsMinor int64, decimals int) (saleTaxes, error) {
	out := saleTaxes{lines: make([]float64, len(computed)), computed: computed, total: goodsMinor}
	for i, t := range computed {
		out.lines[i] = money.Round(math.Max(0, t.Tax), decimals)
		lineMinor, ok := money.ToMinorChecked(out.lines[i], decimals)
		if !ok || lineMinor < 0 || lineMinor > math.MaxInt64-out.taxMinor {
			return saleTaxes{}, apperr.Validation("sale tax exceeds the supported range")
		}
		out.taxMinor += lineMinor
	}
	if !p.PricesIncludeTax {
		if out.taxMinor > math.MaxInt64-out.total {
			return saleTaxes{}, apperr.Validation("sale total exceeds the supported range")
		}
		out.total += out.taxMinor
	}
	return out, nil
}

func setKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

// resolveSaleModifierDelta sums verified positive price_delta amounts across active
// POSModifierOption rows scoped to tenantID/companyID, rejecting missing or inactive modifiers.
func (s *DefaultService) resolveSaleModifierDelta(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	optionIDs []string,
	decimals int,
) (float64, error) {
	if repo == nil {
		return 0, apperr.Internal("modifier repository port is unavailable", nil)
	}
	if len(optionIDs) > 50 {
		return 0, apperr.Validation("too many modifiers on one line")
	}
	cleaned := make([]string, 0, len(optionIDs))
	unique := make([]any, 0, len(optionIDs))
	seen := make(map[string]struct{}, len(optionIDs))
	for _, rawID := range optionIDs {
		modID := strings.TrimSpace(rawID)
		if modID == "" {
			continue
		}
		cleaned = append(cleaned, modID)
		if _, dup := seen[modID]; !dup {
			seen[modID] = struct{}{}
			unique = append(unique, modID)
		}
	}
	if len(unique) == 0 {
		return 0, nil
	}

	filter := map[string]any{
		"tenant_id":        tenantID,
		"id":               map[string]any{"$in": unique},
		"include_archived": true,
		"__skip_total":     true,
	}
	if companyID != "" {
		filter["company_id"] = companyID
	}
	rows, _, err := repo.List(ctx, "POSModifierOption", filter, int32(len(unique)), 0)
	if err != nil {
		return 0, err
	}
	byID := make(map[string]map[string]any, len(rows))
	for _, opt := range rows {
		id := strings.TrimSpace(crud.Stringify(opt["id"]))
		if id == "" {
			continue
		}
		if crud.Stringify(opt["tenant_id"]) != tenantID ||
			(companyID != "" && crud.Stringify(opt["company_id"]) != companyID) {
			continue
		}
		byID[id] = opt
	}

	totalDelta := 0.0
	for _, modID := range cleaned {
		opt, ok := byID[modID]
		if !ok {
			return 0, apperr.Validation("unknown or inaccessible modifier option: " + modID)
		}
		if archived, ok := opt["archived"].(bool); ok && archived {
			return 0, apperr.Validation("modifier option is archived: " + modID)
		}
		if active, ok := opt["is_active"].(bool); ok && !active {
			return 0, apperr.Validation("modifier option is inactive: " + modID)
		}
		delta := conv.ToFloat64(opt["price_delta"])
		if math.IsNaN(delta) || math.IsInf(delta, 0) || delta < 0 {
			return 0, apperr.Validation("invalid price delta for modifier option: " + modID)
		}
		totalDelta = money.Round(totalDelta+delta, decimals)
	}
	return money.Round(totalDelta, decimals), nil
}
