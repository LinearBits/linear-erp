package pricing

import (
	"errors"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// errPricingUnavailable is what every pricing node fails with when the sales
// pricing service is not part of the run's environment: a price cannot be
// resolved without it, and a made-up price would end up on a sale.
var errPricingUnavailable = errors.New("pricing service is not available: enable the sales plugin to resolve prices")

func envPricing(nc nodes.NodeContext) (nodes.PricingService, error) {
	if env, ok := nc.Env.(nodes.Env); ok && env.Pricing != nil {
		return env.Pricing, nil
	}
	return nil, errPricingUnavailable
}

// latestPrice picks the unit price a node works on out of candidates listed
// newest first: the first one above zero. A zero, or a value that is not a
// number, means "no price here" and the next candidate is tried. A negative
// candidate is an upstream fault and fails the node, whether or not another
// candidate could stand in for it. found reports whether any candidate
// carried a number; price is 0 when none was above zero.
func latestPrice(candidates ...any) (price float64, found bool, err error) {
	for _, candidate := range candidates {
		n, ok := nodes.ToNumber(candidate)
		if !ok {
			continue
		}
		if n < 0 {
			return 0, false, fmt.Errorf("unit price %s is negative; a price cannot be below zero", nodes.FormatNumber(n))
		}
		found = true
		if price == 0 {
			price = n
		}
	}
	return price, found, nil
}

// --- pricing-get-product-base ---

type GetProductBaseNode struct{}

var getProductBaseType = nodes.NodeType{
	ID: "pricing-get-product-base", Name: "Product base price", Type: "pricing-get-product-base",
	Category:    nodes.CategoryLogic,
	Description: "Load product catalog base price and cost.", Icon: "tag",
	Tags: []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Logic input with product_id", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "base_price", Type: "number", Description: "Catalog base unit price"},
		{Name: "product", Type: "json", Description: "Product record"},
		{Name: "cost", Type: "number", Description: "Product cost"},
		{Name: "context", Type: "json", Description: "Accumulated pricing context"},
	},
}

func (GetProductBaseNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	pricing, err := envPricing(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	productID := nodes.CoerceString(ctx["product_id"])
	if productID == "" {
		return nodes.NodeResult{Error: "product_id is required"}, nil
	}
	basePrice, product, cost, err := pricing.GetProductBase(nodes.ExecutionContext(nc.Ctx, getProductBaseType.ID), productID)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	next := maps.MergeAny(ctx, map[string]any{
		"product_id":   productID,
		"base_price":   basePrice,
		"product":      product,
		"cost":         cost,
		"price_source": "base_price",
	})
	return nodes.NodeResult{Outputs: map[string]any{
		"base_price": basePrice,
		"product":    product,
		"cost":       cost,
		"context":    next,
	}}, nil
}

// --- pricing-resolve-variant ---

type ResolveVariantNode struct{}

var resolveVariantType = nodes.NodeType{
	ID: "pricing-resolve-variant", Name: "Variant price", Type: "pricing-resolve-variant",
	Category:    nodes.CategoryLogic,
	Description: "Resolve variant catalog unit price.", Icon: "layers",
	Tags: []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Pricing context with product", Required: true},
		{Name: "product", Type: "json", Description: "Product record"},
	},
	Outputs: []nodes.Parameter{
		{Name: "catalog_unit_price", Type: "number", Description: "Catalog unit price after variant"},
		{Name: "context", Type: "json", Description: "Updated pricing context"},
	},
}

func (ResolveVariantNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	pricing, err := envPricing(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	product := nodes.CoerceMap(nc.Inputs["product"])
	if product == nil {
		product = nodes.CoerceMap(ctx["product"])
	}
	variantID := nodes.CoerceString(ctx["variant_id"])
	unitPrice, err := pricing.ResolveVariantCatalogPrice(nodes.ExecutionContext(nc.Ctx, resolveVariantType.ID), product, variantID)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	next := maps.MergeAny(ctx, map[string]any{
		"catalog_unit_price": unitPrice,
		"base_price":         unitPrice,
	})
	return nodes.NodeResult{Outputs: map[string]any{
		"catalog_unit_price": unitPrice,
		"context":            next,
	}}, nil
}

// --- pricing-apply-price-list ---

type ApplyPriceListNode struct{}

var applyPriceListType = nodes.NodeType{
	ID: "pricing-apply-price-list", Name: "Apply price list", Type: "pricing-apply-price-list",
	Category:    nodes.CategoryLogic,
	Description: "Apply customer or group price list overrides.", Icon: "list",
	Tags: []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Pricing context", Required: true},
		{Name: "base_price", Type: "number", Description: "Starting unit price"},
	},
	Outputs: []nodes.Parameter{
		{Name: "list_price", Type: "number", Description: "Price after list rules"},
		{Name: "price_source", Type: "string", Description: "Price source label"},
		{Name: "context", Type: "json", Description: "Updated pricing context"},
	},
}

func (ApplyPriceListNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	pricing, err := envPricing(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	basePrice, _, err := latestPrice(nc.Inputs["base_price"], ctx["catalog_unit_price"], ctx["base_price"])
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	listPrice, source, _, err := pricing.ApplyPriceListWithContext(
		nodes.ExecutionContext(nc.Ctx, applyPriceListType.ID),
		ctx,
		basePrice,
	)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	next := maps.MergeAny(ctx, map[string]any{
		"list_price":   listPrice,
		"base_price":   listPrice,
		"price_source": source,
	})
	return nodes.NodeResult{Outputs: map[string]any{
		"list_price":   listPrice,
		"price_source": source,
		"context":      next,
	}}, nil
}

// --- pricing-apply-qty-break ---

type ApplyQtyBreakNode struct{}

var applyQtyBreakType = nodes.NodeType{
	ID: "pricing-apply-qty-break", Name: "Quantity break", Type: "pricing-apply-qty-break",
	Category:    nodes.CategoryLogic,
	Description: "Apply ERP quantity break pricing.", Icon: "bar-chart",
	Tags: []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Pricing context", Required: true},
		{Name: "price", Type: "number", Description: "Current unit price"},
	},
	Outputs: []nodes.Parameter{
		{Name: "final_price", Type: "number", Description: "Unit price after break"},
		{Name: "break_applied", Type: "boolean", Description: "Whether a break lowered price"},
		{Name: "context", Type: "json", Description: "Updated pricing context"},
	},
}

func (ApplyQtyBreakNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	pricing, err := envPricing(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	price, _, err := latestPrice(nc.Inputs["price"], ctx["list_price"], ctx["base_price"])
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	qty := nodes.CoerceFloat64(ctx["quantity"])
	finalPrice, applied, err := pricing.ApplyQuantityBreak(nodes.ExecutionContext(nc.Ctx, applyQtyBreakType.ID), nodes.CoerceString(ctx["product_id"]), qty, price)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	source := nodes.CoerceString(ctx["price_source"])
	if applied {
		source = "quantity_break"
	}
	next := maps.MergeAny(ctx, map[string]any{
		"final_price":   finalPrice,
		"base_price":    finalPrice,
		"price_source":  source,
		"break_applied": applied,
	})
	return nodes.NodeResult{Outputs: map[string]any{
		"final_price":   finalPrice,
		"break_applied": applied,
		"context":       next,
	}}, nil
}

// --- pricing-apply-customer-discount ---

// customerDiscount is the answer of a rule's table that says whether the
// customer's own discount still comes off the price it gave.
const customerDiscount = "customer_discount"

type ApplyCustomerDiscountNode struct{}

var applyCustomerDiscountType = nodes.NodeType{
	ID: "pricing-apply-customer-discount", Name: "Customer's discount", Type: "pricing-apply-customer-discount",
	Category:    nodes.CategoryLogic,
	Description: "Take off what the customer always gets: the trade tier's percentage, else the membership's, else the customer group's. A table that answers customer_discount = false keeps its price as it is.",
	Icon:        "users",
	Tags:        []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Pricing context with customer_id", Required: true},
		{Name: "price", Type: "number", Description: "Unit price (defaults to the latest price in the context)"},
	},
	Outputs: []nodes.Parameter{
		{Name: "final_price", Type: "number", Description: "Unit price after the discount"},
		{Name: "discount_applied", Type: "boolean", Description: "Whether the customer has a discount"},
		{Name: "context", Type: "json", Description: "Updated pricing context"},
	},
}

func (ApplyCustomerDiscountNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	pricing, err := envPricing(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	price, _, err := latestPrice(nc.Inputs["price"], ctx["unit_price"], ctx["final_price"], ctx["list_price"], ctx["base_price"])
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	if givenAway(ctx) {
		price = 0
	}
	if wanted, answered := ctx[customerDiscount].(bool); price == 0 || (answered && !wanted) {
		return nodes.NodeResult{Outputs: map[string]any{"final_price": price, "discount_applied": false, "context": ctx}}, nil
	}
	discounted, source, applied, err := pricing.ApplyCustomerDiscount(nodes.ExecutionContext(nc.Ctx, applyCustomerDiscountType.ID), ctx, price)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	next := ctx
	if applied {
		answers := map[string]any{"unit_price": discounted, "final_price": discounted, "price_source": source}
		if total, ok := wholeLine(ctx); ok {
			answers[lineTotal] = total * discounted / price
		}
		next = maps.MergeAny(ctx, answers)
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"final_price":      discounted,
		"discount_applied": applied,
		"context":          next,
	}}, nil
}

// lineTotal is what the whole line costs: a table may answer it (three for 10)
// instead of a price per unit.
const lineTotal = "line_total"

func wholeLine(ctx map[string]any) (float64, bool) {
	total, ok := nodes.ToNumber(ctx[lineTotal])
	return total, ok && total >= 0
}

// givenAway reports that the rule's table answered a price of zero for a
// product that has one: the item is free, which is not a missing price.
func givenAway(ctx map[string]any) bool {
	answered, ok := nodes.ToNumber(ctx["unit_price"])
	return ok && answered == 0 &&
		(nodes.CoerceFloat64(ctx["list_price"]) > 0 || nodes.CoerceFloat64(ctx["base_price"]) > 0)
}

// --- pricing-min-price-guard ---

// MinPriceGuardNode ends the pricing.resolve graph: it takes the latest price
// the earlier steps produced and builds the result. It applies no floor of its
// own: the minimum price is the pricing.min_price_guard rule, which the sales
// module applies to every resolved price (applyMinPriceGuard) and to every
// sale and order line (minPriceFloor). The type id stays because the seeded
// pricing.resolve graphs end on it.
type MinPriceGuardNode struct{}

var minPriceGuardType = nodes.NodeType{
	ID: "pricing-min-price-guard", Name: "Final price", Type: "pricing-min-price-guard",
	Category:    nodes.CategoryLogic,
	Description: "Build the pricing.resolve result from the latest price in the context. Fails when that price is not above zero, unless the table gave the item away with a price of 0. The minimum price floor is the pricing.min_price_guard rule, applied after this graph.",
	Icon:        "shield",
	Tags:        []string{"Logic", "Pricing", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Pricing context", Required: true},
		{Name: "price", Type: "number", Description: "Unit price (defaults to the latest price in the context)"},
	},
	Outputs: []nodes.Parameter{
		{Name: "guarded_price", Type: "number", Description: "Final unit price"},
		{Name: "result", Type: "json", Description: "Final pricing.resolve output"},
		{Name: "context", Type: "json", Description: "Updated pricing context"},
	},
}

func (MinPriceGuardNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	ctx := nodes.ContextFromInputs(nc)
	guarded, err := priceToGuard(nc, ctx)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	free := givenAway(ctx) && nc.Inputs["price"] == nil
	if free {
		guarded = 0
	}
	if guarded <= 0 && !free {
		return nodes.NodeResult{Error: "unit price is zero; a price must be above zero"}, nil
	}
	// A quantity break or a price list may be a percentage of the price, so
	// the result is written in the minor units of the company's currency.
	decimals := money.MaxDecimals
	if env, ok := nc.Env.(nodes.Env); ok && env.Currency != "" {
		decimals = money.Decimals(env.Currency)
		if guarded = money.Round(guarded, decimals); guarded <= 0 && !free {
			return nodes.NodeResult{Error: "unit price rounds to zero in the company's currency; a price must be above zero"}, nil
		}
	}

	qty := nodes.CoerceFloat64(ctx["quantity"])
	if qty <= 0 {
		qty = 1
	}
	source := nodes.CoerceString(ctx["price_source"])
	if source == "" {
		source = "logic_table"
	}
	total, answered := wholeLine(ctx)
	if !answered {
		total = guarded * qty
	}
	result := map[string]any{
		"product_id":   nodes.CoerceString(ctx["product_id"]),
		"final_price":  guarded,
		"price_source": source,
		"quantity":     qty,
		lineTotal:      money.Round(total, decimals),
	}
	if bp := nodes.CoerceFloat64(ctx["base_price"]); bp > 0 {
		result["base_price"] = bp
	}
	if vid := nodes.CoerceString(ctx["variant_id"]); vid != "" {
		result["variant_id"] = vid
	}
	next := maps.MergeAny(ctx, map[string]any{
		"final_price":  guarded,
		"price_source": source,
	})
	return nodes.NodeResult{Outputs: map[string]any{
		"guarded_price": guarded,
		"result":        result,
		"context":       next,
	}}, nil
}

// priceToGuard finds the unit price the guard protects: the price input, else
// the latest price an earlier pricing step left behind (a decision table's
// unit_price, a quantity break's final_price, the list price, the base price).
// It is 0 when the steps so far only produced zero prices; the caller fails. No price at all fails here: the guard was wired to nothing.
func priceToGuard(nc nodes.NodeContext, ctx map[string]any) (float64, error) {
	price, found, err := latestPrice(
		nc.Inputs["price"],
		ctx["unit_price"],
		ctx["final_price"],
		nodes.CoerceMap(nc.Inputs["output"])["unit_price"],
		nodes.CoerceMap(nc.Inputs["input"])["unit_price"],
		ctx["list_price"],
		ctx["base_price"],
	)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, errors.New("no unit price to guard: wire the price input or a pricing context that carries a price")
	}
	return price, nil
}

func init() {
	nodes.Register[GetProductBaseNode](getProductBaseType)
	nodes.Register[ResolveVariantNode](resolveVariantType)
	nodes.Register[ApplyPriceListNode](applyPriceListType)
	nodes.Register[ApplyQtyBreakNode](applyQtyBreakType)
	nodes.Register[ApplyCustomerDiscountNode](applyCustomerDiscountType)
	nodes.Register[MinPriceGuardNode](minPriceGuardType)
}
