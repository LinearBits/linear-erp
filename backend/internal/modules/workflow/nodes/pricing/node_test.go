package pricing

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// fakePricing is a catalog with one product and fixed price rules.
type fakePricing struct {
	basePrice    float64
	cost         float64
	variantPrice float64
	listPrice    float64
	listSource   string
	breakPrice   float64
	breakApplied bool
	discountPct  float64
	err          error

	gotListBase float64
	gotBreakQty float64
	gotBreakIn  float64
}

func (f *fakePricing) GetProductBase(_ context.Context, productID string) (float64, map[string]any, float64, error) {
	if f.err != nil {
		return 0, nil, 0, f.err
	}
	return f.basePrice, map[string]any{"id": productID}, f.cost, nil
}

func (f *fakePricing) ResolveVariantCatalogPrice(context.Context, map[string]any, string) (float64, error) {
	return f.variantPrice, f.err
}

func (f *fakePricing) ApplyPriceList(context.Context, string, string, string, float64) (float64, string, bool, error) {
	return 0, "", false, errors.New("the nodes use ApplyPriceListWithContext")
}

func (f *fakePricing) ApplyPriceListWithContext(_ context.Context, _ map[string]any, basePrice float64) (float64, string, bool, error) {
	f.gotListBase = basePrice
	return f.listPrice, f.listSource, true, f.err
}

func (f *fakePricing) ApplyQuantityBreak(_ context.Context, _ string, quantity, currentPrice float64) (float64, bool, error) {
	f.gotBreakQty, f.gotBreakIn = quantity, currentPrice
	return f.breakPrice, f.breakApplied, f.err
}

func (f *fakePricing) ApplyCustomerDiscount(_ context.Context, pricingCtx map[string]any, currentPrice float64) (float64, string, bool, error) {
	if f.err != nil || pricingCtx["customer_id"] == nil || f.discountPct == 0 {
		return currentPrice, "", false, f.err
	}
	return currentPrice * (100 - f.discountPct) / 100, "membership_tier", true, nil
}

func run(t *testing.T, node nodes.ExecutableNode, env any, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := node.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: inputs})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

// A missing pricing service used to make pricing-get-product-base return
// base_price 0 as a success. Every pricing node that needs the service fails.
func TestPricingNodesFailWithoutThePricingService(t *testing.T) {
	inputs := map[string]any{"input": map[string]any{"product_id": "p1"}, "context": map[string]any{"product_id": "p1"}}
	for name, node := range map[string]nodes.ExecutableNode{
		"pricing-get-product-base": GetProductBaseNode{},
		"pricing-resolve-variant":  ResolveVariantNode{},
		"pricing-apply-price-list": ApplyPriceListNode{},
		"pricing-apply-qty-break":  ApplyQtyBreakNode{},
		"customer's discount":      ApplyCustomerDiscountNode{},
	} {
		for _, env := range []any{nil, nodes.Env{}} {
			res := run(t, node, env, inputs)
			if !strings.Contains(res.Error, "pricing service is not available") {
				t.Fatalf("%s: want the unavailable error, got %q", name, res.Error)
			}
			if len(res.Outputs) != 0 {
				t.Fatalf("%s: a failed node must not emit a price, got %#v", name, res.Outputs)
			}
		}
	}
}

func TestGetProductBaseNode(t *testing.T) {
	env := nodes.Env{Pricing: &fakePricing{basePrice: 40, cost: 25}}
	res := run(t, GetProductBaseNode{}, env, map[string]any{"input": map[string]any{"product_id": "p1", "quantity": 3.0}})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	ctx := res.Outputs["context"].(map[string]any)
	if res.Outputs["base_price"] != 40.0 || res.Outputs["cost"] != 25.0 || ctx["base_price"] != 40.0 || ctx["cost"] != 25.0 || ctx["quantity"] != 3.0 || ctx["price_source"] != "base_price" {
		t.Fatalf("outputs = %#v", res.Outputs)
	}
	if res := run(t, GetProductBaseNode{}, env, map[string]any{"input": map[string]any{}}); res.Error != "product_id is required" {
		t.Fatalf("missing product: %q", res.Error)
	}
	failing := nodes.Env{Pricing: &fakePricing{err: errors.New("product p9 not found")}}
	if res := run(t, GetProductBaseNode{}, failing, map[string]any{"input": map[string]any{"product_id": "p9"}}); res.Error != "product p9 not found" {
		t.Fatalf("catalog error must fail the node, got %q", res.Error)
	}
}

func TestPriceListAndQuantityBreakUseTheLatestPrice(t *testing.T) {
	pricing := &fakePricing{variantPrice: 44, listPrice: 38, listSource: "price_list", breakPrice: 35, breakApplied: true}
	env := nodes.Env{Pricing: pricing}

	variant := run(t, ResolveVariantNode{}, env, map[string]any{"context": map[string]any{"product_id": "p1", "product": map[string]any{"id": "p1"}, "base_price": 40.0}})
	if variant.Outputs["catalog_unit_price"] != 44.0 {
		t.Fatalf("variant = %#v", variant.Outputs)
	}

	list := run(t, ApplyPriceListNode{}, env, map[string]any{"context": variant.Outputs["context"]})
	if pricing.gotListBase != 44 {
		t.Fatalf("the price list must start from the variant price, started from %v", pricing.gotListBase)
	}
	listCtx := list.Outputs["context"].(map[string]any)
	if list.Outputs["list_price"] != 38.0 || list.Outputs["price_source"] != "price_list" || listCtx["base_price"] != 38.0 {
		t.Fatalf("list = %#v", list.Outputs)
	}

	listCtx["quantity"] = 12.0
	qty := run(t, ApplyQtyBreakNode{}, env, map[string]any{"context": listCtx})
	if pricing.gotBreakQty != 12 || pricing.gotBreakIn != 38 {
		t.Fatalf("the break must see quantity 12 at the list price 38, saw %v at %v", pricing.gotBreakQty, pricing.gotBreakIn)
	}
	qtyCtx := qty.Outputs["context"].(map[string]any)
	if qty.Outputs["final_price"] != 35.0 || qty.Outputs["break_applied"] != true || qtyCtx["price_source"] != "quantity_break" {
		t.Fatalf("qty = %#v", qty.Outputs)
	}
	if listCtx["final_price"] != nil {
		t.Fatal("a node must not write into the context it was given")
	}
}

// A company that writes its own prices keeps the discounts it promised its
// members, unless a row of its table says that the price is net.
func TestCustomersDiscountComesOffTheTablesPrice(t *testing.T) {
	env := nodes.Env{Pricing: &fakePricing{discountPct: 10}}
	for name, tc := range map[string]struct {
		ctx        map[string]any
		wantPrice  float64
		wantSource string
	}{
		"off the table's price": {
			ctx:       map[string]any{"customer_id": "c1", "unit_price": 30.0, "base_price": 40.0, "price_source": "quantity_break"},
			wantPrice: 27, wantSource: "membership_tier",
		},
		"off the list price when the table gave none": {
			ctx:       map[string]any{"customer_id": "c1", "list_price": 38.0, "base_price": 40.0, "price_source": "price_list"},
			wantPrice: 34.2, wantSource: "membership_tier",
		},
		"a net price stays": {
			ctx:       map[string]any{"customer_id": "c1", "unit_price": 30.0, "base_price": 40.0, "price_source": "quantity_break", "customer_discount": false},
			wantPrice: 30, wantSource: "quantity_break",
		},
		"a walk-in customer has none": {
			ctx:       map[string]any{"unit_price": 30.0, "base_price": 40.0, "price_source": "quantity_break", "customer_discount": true},
			wantPrice: 30, wantSource: "quantity_break",
		},
		"an item the table gives away stays free": {
			ctx:       map[string]any{"customer_id": "c1", "unit_price": 0.0, "base_price": 40.0, "price_source": "gift"},
			wantPrice: 0, wantSource: "gift",
		},
	} {
		t.Run(name, func(t *testing.T) {
			step := run(t, ApplyCustomerDiscountNode{}, env, map[string]any{"context": tc.ctx})
			if step.Error != "" || step.Outputs["final_price"] != tc.wantPrice {
				t.Fatalf("step = %q %#v", step.Error, step.Outputs)
			}
			if tc.ctx["final_price"] != nil {
				t.Fatal("a node must not write into the context it was given")
			}
			final := run(t, MinPriceGuardNode{}, env, map[string]any{"context": step.Outputs["context"]})
			if final.Error != "" {
				t.Fatal(final.Error)
			}
			result := final.Outputs["result"].(map[string]any)
			if result["final_price"] != tc.wantPrice || result["price_source"] != tc.wantSource {
				t.Fatalf("result = %#v, want %v from %q", result, tc.wantPrice, tc.wantSource)
			}
		})
	}
	failing := nodes.Env{Pricing: &fakePricing{err: errors.New("the customer cannot be read")}}
	if res := run(t, ApplyCustomerDiscountNode{}, failing, map[string]any{"context": map[string]any{"base_price": 4.0}}); res.Error != "the customer cannot be read" {
		t.Fatalf("a service error must fail the node, got %q", res.Error)
	}
}

// A table may price the whole line, such as three for 100, and the customer's
// discount comes off that too.
func TestAPriceForTheWholeLineIsKept(t *testing.T) {
	env := nodes.Env{Pricing: &fakePricing{discountPct: 10}}
	for name, tc := range map[string]struct {
		ctx  map[string]any
		want float64
	}{
		"three for 100":                       {map[string]any{"base_price": 40.0, "quantity": 3.0, "line_total": 100.0}, 100},
		"three for 100, less the discount":    {map[string]any{"customer_id": "c1", "base_price": 40.0, "quantity": 3.0, "line_total": 100.0}, 90},
		"three for 100 and nothing off":       {map[string]any{"customer_id": "c1", "base_price": 40.0, "quantity": 3.0, "line_total": 100.0, "customer_discount": false}, 100},
		"three for nothing":                   {map[string]any{"customer_id": "c1", "base_price": 40.0, "quantity": 3.0, "line_total": 0.0}, 0},
		"no total: the price times three":     {map[string]any{"base_price": 40.0, "quantity": 3.0}, 120},
		"a total below zero is not an answer": {map[string]any{"base_price": 40.0, "quantity": 3.0, "line_total": -1.0}, 120},
	} {
		t.Run(name, func(t *testing.T) {
			step := run(t, ApplyCustomerDiscountNode{}, env, map[string]any{"context": tc.ctx})
			final := run(t, MinPriceGuardNode{}, env, map[string]any{"context": step.Outputs["context"]})
			if step.Error != "" || final.Error != "" {
				t.Fatal(step.Error, final.Error)
			}
			if got := final.Outputs["result"].(map[string]any)["line_total"]; got != tc.want {
				t.Fatalf("the line costs %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMinPriceGuard(t *testing.T) {
	cases := []struct {
		name      string
		inputs    map[string]any
		wantPrice float64
		wantTotal float64
		wantError string
	}{
		{
			name:      "the price input stands; the node applies no floor of its own",
			inputs:    map[string]any{"price": 10.5, "context": map[string]any{"cost": 10.0, "min_margin_pct": 10.0, "quantity": 3.0}},
			wantPrice: 10.5, wantTotal: 31.5,
		},
		{
			name:      "a zero price fails even with a cost and a margin",
			inputs:    map[string]any{"price": 0.0, "context": map[string]any{"cost": 10.0, "min_margin_pct": 25.0}},
			wantError: "a price must be above zero",
		},
		{
			name:      "a zero base price fails",
			inputs:    map[string]any{"context": map[string]any{"base_price": 0.0, "quantity": 2.0}},
			wantError: "a price must be above zero",
		},
		{
			name:      "a decision table price wins over the list price",
			inputs:    map[string]any{"context": map[string]any{"unit_price": 9.0, "list_price": 10.0, "base_price": 10.0}},
			wantPrice: 9, wantTotal: 9,
		},
		{
			name:      "an output map without a price falls through to the list price",
			inputs:    map[string]any{"output": map[string]any{"note": "no price here"}, "context": map[string]any{"list_price": 14.0}},
			wantPrice: 14, wantTotal: 14,
		},
		{
			name:      "the base price is the last resort",
			inputs:    map[string]any{"context": map[string]any{"base_price": 7.25, "quantity": 4.0}},
			wantPrice: 7.25, wantTotal: 29,
		},
		{
			name:      "a negative price fails",
			inputs:    map[string]any{"price": -5.0, "context": map[string]any{"cost": 10.0, "min_margin_pct": 10.0}},
			wantError: "unit price -5 is negative",
		},
		{
			name:      "a negative price fails even when the context carries a positive one",
			inputs:    map[string]any{"price": -5.0, "context": map[string]any{"base_price": 10.0}},
			wantError: "unit price -5 is negative",
		},
		{
			name:      "a negative price left by an earlier step fails even when a later fallback is positive",
			inputs:    map[string]any{"context": map[string]any{"unit_price": "-2.5", "list_price": 10.0, "base_price": 10.0}},
			wantError: "unit price -2.5 is negative",
		},
		{
			name:      "a negative fallback fails even behind a positive price",
			inputs:    map[string]any{"price": 20.0, "context": map[string]any{"base_price": -3.0}},
			wantError: "unit price -3 is negative",
		},
		{
			name:      "no price at all fails",
			inputs:    map[string]any{"context": map[string]any{"product_id": "p1", "cost": 10.0}},
			wantError: "no unit price to guard",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := run(t, MinPriceGuardNode{}, nodes.Env{}, tc.inputs)
			if tc.wantError != "" {
				if !strings.Contains(res.Error, tc.wantError) || len(res.Outputs) != 0 {
					t.Fatalf("want error containing %q and no outputs, got %q %#v", tc.wantError, res.Error, res.Outputs)
				}
				return
			}
			if res.Error != "" {
				t.Fatalf("unexpected error: %s", res.Error)
			}
			result := res.Outputs["result"].(map[string]any)
			if res.Outputs["guarded_price"] != tc.wantPrice || result["final_price"] != tc.wantPrice || result["line_total"] != tc.wantTotal {
				t.Fatalf("guarded %v, result %#v; want price %v total %v", res.Outputs["guarded_price"], result, tc.wantPrice, tc.wantTotal)
			}
		})
	}
}

// A product without a catalog price, run through base price → guard (the
// pricing.resolve.simple template), used to come out as a successful price of
// 0 with a line total of 0. The sale's pricing.resolve consumer discards a
// final_price that is not above zero, so that success was never a price.
func TestBasePriceThenGuardFailsForAProductWithoutAPrice(t *testing.T) {
	env := nodes.Env{Pricing: &fakePricing{basePrice: 0, cost: 0}}
	base := run(t, GetProductBaseNode{}, env, map[string]any{"input": map[string]any{"product_id": "p1", "quantity": 2.0}})
	if base.Error != "" {
		t.Fatalf("unexpected error: %s", base.Error)
	}
	guard := run(t, MinPriceGuardNode{}, env, map[string]any{"context": base.Outputs["context"]})
	if !strings.Contains(guard.Error, "a price must be above zero") || len(guard.Outputs) != 0 {
		t.Fatalf("want the zero-price error and no outputs, got %q %#v", guard.Error, guard.Outputs)
	}

}

// A negative price is an upstream fault. The price list and quantity break
// nodes used to replace it with the next price in the context and carry on.
func TestPriceListAndQuantityBreakFailOnANegativePrice(t *testing.T) {
	cases := []struct {
		name   string
		node   nodes.ExecutableNode
		inputs map[string]any
	}{
		{"price list, negative input", ApplyPriceListNode{}, map[string]any{"base_price": -4.0, "context": map[string]any{"base_price": 40.0}}},
		{"price list, negative variant price", ApplyPriceListNode{}, map[string]any{"context": map[string]any{"catalog_unit_price": -4.0, "base_price": 40.0}}},
		{"quantity break, negative input", ApplyQtyBreakNode{}, map[string]any{"price": -4.0, "context": map[string]any{"list_price": 38.0, "quantity": 12.0}}},
		{"quantity break, negative base price", ApplyQtyBreakNode{}, map[string]any{"context": map[string]any{"list_price": 38.0, "base_price": -4.0}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pricing := &fakePricing{listPrice: 38, breakPrice: 35, gotListBase: -1, gotBreakIn: -1}
			res := run(t, tc.node, nodes.Env{Pricing: pricing}, tc.inputs)
			if !strings.Contains(res.Error, "unit price -4 is negative") || len(res.Outputs) != 0 {
				t.Fatalf("want the negative-price error and no outputs, got %q %#v", res.Error, res.Outputs)
			}
			if pricing.gotListBase != -1 || pricing.gotBreakIn != -1 {
				t.Fatal("a refused price must not reach the pricing service")
			}
		})
	}
}

func TestMinPriceGuardLineTotalHasNoFloatNoise(t *testing.T) {
	res := run(t, MinPriceGuardNode{}, nodes.Env{}, map[string]any{
		"price": 0.1, "context": map[string]any{"quantity": 3.0, "price_source": "price_list", "variant_id": "v1", "base_price": 0.2},
	})
	result := res.Outputs["result"].(map[string]any)
	if result["line_total"] != 0.3 {
		t.Fatalf("0.1 x 3 must be 0.3, got %v", result["line_total"])
	}
	if result["price_source"] != "price_list" || result["variant_id"] != "v1" || result["base_price"] != 0.2 {
		t.Fatalf("result must carry the pricing context, got %#v", result)
	}
}

// A percentage quantity break leaves a price with more decimals than the
// currency has; the result is written in the company's minor units.
func TestMinPriceGuardRoundsToTheCompanyCurrency(t *testing.T) {
	for _, tc := range []struct {
		currency           string
		wantPrice, wantSum float64
	}{
		{"EGP", 32.5, 97.5},
		{"KWD", 32.497, 97.491},
	} {
		res := run(t, MinPriceGuardNode{}, nodes.Env{Currency: tc.currency}, map[string]any{
			"context": map[string]any{"unit_price": 32.49675, "quantity": 3.0},
		})
		result := res.Outputs["result"].(map[string]any)
		if res.Error != "" || result["final_price"] != tc.wantPrice || result["line_total"] != tc.wantSum {
			t.Fatalf("%s: %q %#v", tc.currency, res.Error, result)
		}
	}
}
