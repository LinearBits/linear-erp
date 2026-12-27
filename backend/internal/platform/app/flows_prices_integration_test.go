//go:build integration

package app

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// A company that writes its own price table changes what the till charges, and
// keeps the discounts it promised its customers.
func TestFlowsPrices(t *testing.T) {
	c := newFlowCompany(t, 1)
	product := c.must("a product", c.create(c.first, "Product", map[string]any{
		"name": "Coffee " + uuid.NewString()[:8], "sku": "COF-" + uuid.NewString()[:8], "price": 40,
	}), http.StatusCreated).data["id"]
	group := c.must("a customer group", c.create(c.first, "CustomerGroup", map[string]any{
		"name": "Neighbours " + uuid.NewString()[:8], "discount_percentage": 10,
	}), http.StatusCreated).data["id"]
	neighbour := c.must("a customer", c.create(c.first, "Customer", map[string]any{
		"full_name": "Salma " + uuid.NewString()[:8], "customer_group_id": group,
	}), http.StatusCreated).data["id"]

	asks := func(what, figure string, customer any, quantity float64, want, wantSource string) {
		t.Helper()
		got := c.must(what, c.do(c.first, "resolvePrice", map[string]any{
			"product_id": product, "customer_id": customer, "quantity": quantity, "channel": "pos",
		}), http.StatusOK).data
		price, err := decimal.NewFromString(fmt.Sprint(got[figure]))
		if err != nil || !price.Equal(decimal.RequireFromString(want)) || got["price_source"] != wantSource {
			t.Fatalf("%s: charged %v from %v, want %s from %s", what, got[figure], got["price_source"], want, wantSource)
		}
	}
	charges := func(what string, customer any, quantity float64, want, wantSource string) {
		t.Helper()
		asks(what, "final_price", customer, quantity, want, wantSource)
	}

	charges("a neighbour before the rule", neighbour, 10, "36", "customer_group")
	c.put("pricing.resolve", rule{reads: []string{"quantity"}, answers: []string{"unit_price", "price_source", "customer_discount", "line_total"}, rows: [][]string{
		{`>= 100`, `15`, `"pallet"`, `false`, ``},
		{`>= 10`, `base_price / 2`, `"box"`, ``, ``},
		{`7`, `0`, `"gift"`, ``, ``},
		{`3`, ``, `"three_for_100"`, ``, `100`},
		{``, `base_price`, `"base_price"`, ``, ``},
	}})
	charges("a box for a passer-by", nil, 10, "20", "box")
	charges("a box for a neighbour", neighbour, 10, "18", "customer_group")
	charges("a pallet at a net price", neighbour, 100, "15", "pallet")
	charges("an item the table gives away", neighbour, 7, "0", "gift")
	charges("a single one", neighbour, 1, "36", "customer_group")
	charges("one of three for 100", nil, 3, "33.333", "three_for_100")
	asks("three for 100", "line_total", nil, 3, "100", "three_for_100")
	asks("three for 100, for a neighbour", "line_total", neighbour, 3, "90", "customer_group")

	c.turnOff("pricing.resolve")
	charges("a neighbour after the rule", neighbour, 10, "36", "customer_group")
}
