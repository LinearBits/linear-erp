//go:build integration

package inventory

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// reorderRule answers inventory.reorder.policy by SKU, and in one warehouse by
// "SKU@warehouse"; anything else keeps the item's own level.
type reorderRule struct {
	source   string
	revision string
	answers  map[string]map[string]any
	asked    []string
	inputs   map[string]map[string]any
}

func (r *reorderRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	key := fmt.Sprint(input["sku"])
	if at := fmt.Sprintf("%s@%v", key, input["warehouse_id"]); r.answers[at] != nil {
		key = at
	}
	r.asked = append(r.asked, key)
	if r.inputs == nil {
		r.inputs = map[string]map[string]any{}
	}
	r.inputs[key] = input
	out := map[string]any{"reorder": true}
	for name, value := range r.answers[key] {
		out[name] = value
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": r.source, "revision_id": r.revision, "revision": 1}}, nil
}
func (*reorderRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*reorderRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r *reorderRule) Own(context.Context, string) (bool, error)       { return r.source == "company", nil }

// The company's own reorder rule decides which items the plan lists, with their
// level, quantity and priority, and what the low-stock figure counts; the
// platform's is not asked.
func TestReorderItemsFollowTheCompanyRule(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tn, co := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tn, co, "Reorder Tenant", "Shop A")
	t.Cleanup(func() {
		runner.Register(nil)
		for _, table := range []string{"stock_levels", "product_warehouse_settings", "product_variants", "products", "warehouses"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tn)
		}
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tn, CompanyID: co})
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	id := func(name string) string { return name + "-" + co }
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $3, $4, 'Main'), ($2, $3, $4, 'Shop')`, id("main"), id("shop"), tn, co)
	product := func(sku string, level, quantity, maximum, cost float64, lead int) {
		exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, reorder_quantity, max_stock_level, cost_price, lead_time_days)
			VALUES ($1, $2, $3, $4, $4, $5, $6, $7, $8, $9)`, id(sku), tn, co, sku, level, quantity, maximum, cost, lead)
	}
	stock := func(sku, warehouse string, quantity float64) {
		exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available) VALUES ($1, $2, $3, $4, $5, $6, $6)`,
			uuid.NewString(), tn, co, id(sku), id(warehouse), quantity)
	}
	own := func(sku, warehouse string, level, maximum float64) {
		exec(`INSERT INTO product_warehouse_settings (id, tenant_id, company_id, product_id, warehouse_id, reorder_level, max_stock_level) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, 0))`,
			uuid.NewString(), tn, co, id(sku), id(warehouse), level, maximum)
	}
	product("RICE", 5, 30, 80, 12, 4) // 4 on hand: low by its own level
	stock("RICE", "main", 4)
	product("TEA", 5, 0, 0, 3, 0) // 3 + 4: not low
	stock("TEA", "main", 3)
	stock("TEA", "shop", 4)
	product("SALT", 6, 0, 0, 1, 0) // 5: low
	stock("SALT", "main", 5)
	product("OIL", 0, 0, 0, 9, 0) // the shop is low by its own level, main could spare some
	stock("OIL", "main", 90)
	stock("OIL", "shop", 2)
	own("OIL", "main", 10, 60)
	own("OIL", "shop", 5, 20)

	catalog := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return stockfacts.New(pool), true, nil
	}
	port, figures := NewReorderPort(pool, catalog), NewLowStockPort(pool, catalog)
	everywhere := plugincaps.ReorderQuery{TenantID: tn, CompanyID: co}
	low := func() string {
		t.Helper()
		items, err := port.ReorderItems(ctx, everywhere)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, item := range items {
			if item.Low() {
				out = append(out, fmt.Sprintf("%s %v/%v %v%s", item.SKU, item.OnHand, item.Threshold, item.SuggestedQuantity, item.Priority))
			}
			for _, w := range item.Warehouses {
				if w.Low() {
					out = append(out, fmt.Sprintf("%s@%s %v/%v %v%s", item.SKU, strings.TrimSuffix(w.WarehouseID, "-"+co), w.OnHand, w.Threshold, w.SuggestedQuantity, w.Priority))
				}
			}
		}
		count, _, err := figures.LowStockCountAndSample(ctx, plugincaps.LowStockQuery{TenantID: tn, CompanyID: co})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(count, ": ", strings.Join(out, ", "))
	}
	without := "3: OIL@shop 2/5 0, RICE 4/5 0, SALT 5/6 0"
	if got := low(); got != without {
		t.Fatalf("without a rule: %s, want %s", got, without)
	}
	rule := &reorderRule{source: "platform", revision: uuid.NewString(), answers: map[string]map[string]any{
		"RICE":              {"low_stock_level": 5.0, "suggested_quantity": 24.0, "priority": "urgent"},
		"TEA":               {"low_stock_level": 8.0},
		"SALT":              {"reorder": false},
		"OIL@" + id("shop"): {"low_stock_level": 3.0, "suggested_quantity": 500.0},
		"OIL@" + id("main"): {"reorder": false},
	}}
	runner.Register(rule)
	if got := low(); got != without || len(rule.asked) != 0 {
		t.Fatalf("under the platform's rule: %s, asked %v; want %s and no questions", got, rule.asked, without)
	}

	rule.source = "company"
	// The shop has room for 18 more.
	ruled := "3: OIL@shop 2/3 18, RICE 4/5 24urgent, TEA 7/8 0"
	if got := low(); got != ruled {
		t.Fatalf("under the company's rule: %s, want %s", got, ruled)
	}
	for key, want := range map[string]map[string]any{
		"RICE":              {"product_id": id("RICE"), "warehouse_id": id("main"), "on_hand": 4.0, "reorder_point": 5.0, "reorder_quantity": 30.0, "max_stock_level": 80.0, "warehouse_max_stock": 0.0, "unit_cost": 12.0, "lead_time_days": 4.0},
		"TEA":               {"warehouse_id": "", "on_hand": 7.0},
		"OIL@" + id("shop"): {"on_hand": 2.0, "reorder_point": 5.0, "max_stock_level": 0.0, "warehouse_max_stock": 20.0},
	} {
		for name, value := range want {
			if got := rule.inputs[key][name]; got != value {
				t.Errorf("%s: %s = %v, want %v", key, name, got, value)
			}
		}
	}

	// A warehouse the rule holds back keeps its level: it gives away no more
	// than it has over its maximum.
	items, err := port.ReorderItems(ctx, everywhere)
	if err != nil {
		t.Fatal(err)
	}
	oil := items[slices.IndexFunc(items, func(i plugincaps.ReorderItem) bool { return i.SKU == "OIL" })]
	if main := oil.Warehouses[0]; main.WarehouseID != id("main") || !main.HeldBack || main.Threshold != 10 || main.MaxStock != 60 {
		t.Fatalf("main = %+v, want it held back with its own level", main)
	}

	// The answers stay while the rule and the figures do: a list asks one
	// question more, not one for every item again.
	rule.asked = nil
	if got := low(); got != ruled || len(rule.asked) != 2 {
		t.Fatalf("again: %s, asked %v; want %s and one question for each list", got, rule.asked, ruled)
	}
	exec(`UPDATE stock_levels SET quantity_on_hand = 9 WHERE product_id = $1 AND warehouse_id = $2`, id("TEA"), id("main"))
	rule.answers["RICE"], rule.revision = map[string]any{"low_stock_level": 1.0}, uuid.NewString()
	if got, want := low(), "1: OIL@shop 2/3 18"; got != want {
		t.Fatalf("after the rule and the stock changed: %s, want %s", got, want)
	}

	// A forecast asks for its products, those the warehouse holds none of too.
	planCtx, decisions := logicinvoke.WithDecisions(ctx)
	asked := []plugincaps.StockedItem{
		{ProductID: id("OIL"), SKU: "OIL", Threshold: "0"}, {ProductID: id("RICE"), SKU: "RICE", Threshold: "5"}, {ProductID: id("SALT"), SKU: "SALT", Threshold: "6"},
	}
	advice, err := port.ReorderAdvice(planCtx, plugincaps.ReorderQuery{TenantID: tn, CompanyID: co, WarehouseIDs: []string{id("shop")}, Restricted: true}, asked)
	if err != nil {
		t.Fatal(err)
	}
	if want := []plugincaps.ReorderAdvice{{Level: 3, SuggestedQuantity: 18}, {Level: 1}, {Level: 6, HeldBack: true}}; !slices.Equal(advice, want) {
		t.Fatalf("advice for the shop = %+v, want %+v", advice, want)
	}
	if in := rule.inputs["SALT"]; in["on_hand"] != 0.0 || in["reorder_point"] != 6.0 || in["warehouse_id"] != id("shop") {
		t.Fatalf("asked about salt in the shop = %+v", in)
	}
	if list := decisions.List(); len(list) != 1 || list[0].Key != "inventory.reorder.policy" {
		t.Fatalf("decisions = %+v", list)
	}
	rule.source = "platform"
	if advice, err := port.ReorderAdvice(ctx, everywhere, asked); err != nil || advice != nil {
		t.Fatalf("without a rule of its own: %+v, %v", advice, err)
	}
}
