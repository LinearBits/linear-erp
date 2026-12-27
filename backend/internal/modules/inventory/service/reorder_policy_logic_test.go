package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// reorderRuleExecutor answers inventory.reorder.policy as a rule the company published.
type reorderRuleExecutor struct {
	output map[string]any
	inputs []map[string]any
	source string
	err    string
}

func (e *reorderRuleExecutor) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != inventoryReorderPolicyLogicKey {
		return &runner.Result{}, nil
	}
	e.inputs = append(e.inputs, input)
	source := e.source
	if source == "" {
		source = "company"
	}
	return &runner.Result{Output: e.output, Trace: map[string]any{"source": source, "revision": 1}, Error: e.err}, nil
}
func (*reorderRuleExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*reorderRuleExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The company's inventory.reorder.policy rule sets the low-stock level, may
// veto the event, and adds the quantity and priority a reorder workflow
// uses; the stock row the move left records the decision.
func TestStockLowFollowsTheReorderPolicy(t *testing.T) {
	cases := []struct {
		name      string
		output    map[string]any
		wantEvent bool
		wantLevel float64
	}{
		{name: "rule raises the level", output: map[string]any{"low_stock_level": 8.0, "reorder": true, "suggested_quantity": 40.0, "priority": "urgent"}, wantEvent: true, wantLevel: 8},
		{name: "rule keeps the item level", output: map[string]any{"reorder": true}, wantEvent: false},
		{name: "rule vetoes the event", output: map[string]any{"low_stock_level": 8.0, "reorder": false}, wantEvent: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx := transferTestService(t)
			repo.ListFilterFunc = filterInventoryList
			ds := svc.(*DefaultService)
			ds.catalogLookup = plugincaps.NewCRUDCatalogLookup(ds.deps.CRUD)
			repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
			repo.Seed("Product", map[string]any{
				"id": "p-reorder", "tenant_id": "t1", "company_id": "c1", "name": "Rice", "sku": "RICE", "cost_price": 12.0,
				"reorder_level": 5.0, "reorder_quantity": 30.0, "max_stock_level": 60.0,
			})
			// 9 on hand; selling 2 takes the item to 7: above its own level of 5, at or below a rule level of 8.
			repo.Seed("StockLevel", map[string]any{
				"id": "sl-reorder", "tenant_id": "t1", "company_id": "c1", "product_id": "p-reorder", "warehouse_id": "w1",
				"quantity_on_hand": 9.0, "quantity_available": 9.0,
			})
			exec := &reorderRuleExecutor{output: tc.output}
			runner.Register(exec)
			t.Cleanup(func() { runner.Register(nil) })
			var low []events.Event
			ds.deps.EventBus.Subscribe(events.StockLow, "reorder-test", func(_ context.Context, e events.Event) error {
				low = append(low, e)
				return nil
			})
			if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
				MovementType: "sale", ReferenceID: "sale-1",
				Items: []types.StockUpdateItem{{ProductID: "p-reorder", WarehouseID: "w1", QuantityChange: -2}},
			}); err != nil {
				t.Fatal(err)
			}
			if len(exec.inputs) != 1 {
				t.Fatalf("rule evaluated %d times, want once", len(exec.inputs))
			}
			in := exec.inputs[0]
			if in["on_hand"] != 7.0 || in["reorder_point"] != 5.0 || in["reorder_quantity"] != 30.0 || in["max_stock_level"] != 60.0 || in["sku"] != "RICE" || in["warehouse_id"] != "w1" {
				t.Fatalf("rule input = %+v", in)
			}
			row, _ := repo.Get(ctx, "StockLevel", "sl-reorder")
			if !tc.wantEvent {
				if len(low) != 0 {
					t.Fatalf("stock.low published: %+v", low[0].Payload)
				}
				if logicinvoke.DecisionsFromPayload(row["raw_payload"]) != nil {
					t.Fatalf("decision recorded without an event: %v", row["raw_payload"])
				}
				return
			}
			if len(low) != 1 {
				t.Fatalf("stock.low events = %d, want 1", len(low))
			}
			p := low[0].Payload
			if p["min_level"] != tc.wantLevel || p["quantity"] != 7.0 || p["suggested_quantity"] != 40.0 || p["priority"] != "urgent" {
				t.Fatalf("payload = %+v", p)
			}
			want := []logicinvoke.Decision{{Key: inventoryReorderPolicyLogicKey, Source: "company", Revision: 1, Outcome: "reorder"}}
			if got := logicinvoke.DecisionsFromPayload(row["raw_payload"]); !reflect.DeepEqual(got, want) {
				t.Fatalf("decisions = %+v, want %+v", got, want)
			}
		})
	}
}

// What the rule leaves out stays the item's own, and a rule of the company's own
// never fills a warehouse past the maximum it has there.
func TestReorderRuleAnswer(t *testing.T) {
	item := reorderFacts{productID: "p", onHand: 4, reorderPoint: 5, reorderQuantity: 30}
	shelf := item
	shelf.atWarehouse, shelf.warehouseID, shelf.warehouseMax = true, "w1", 20
	full := shelf
	full.onHand = 20
	for name, tc := range map[string]struct {
		facts  reorderFacts
		source string
		err    string
		output map[string]any
		want   plugincaps.ReorderAdvice
	}{
		"everything":              {facts: item, output: map[string]any{"low_stock_level": 8.0, "reorder": true, "suggested_quantity": 12.5, "priority": " urgent "}, want: plugincaps.ReorderAdvice{Level: 8, SuggestedQuantity: 12.5, Priority: "urgent"}},
		"no level of its own":     {facts: item, output: map[string]any{"low_stock_level": 0.0, "reorder": true, "suggested_quantity": -3.0}, want: plugincaps.ReorderAdvice{Level: 5}},
		"not to be ordered":       {facts: item, output: map[string]any{"reorder": false}, want: plugincaps.ReorderAdvice{Level: 5, HeldBack: true}},
		"it fails":                {facts: item, err: "boom", output: map[string]any{"reorder": false}, want: plugincaps.ReorderAdvice{Level: 5}},
		"more than fits":          {facts: shelf, output: map[string]any{"reorder": true, "suggested_quantity": 100.0}, want: plugincaps.ReorderAdvice{Level: 5, SuggestedQuantity: 16}},
		"less than fits":          {facts: shelf, output: map[string]any{"reorder": true, "suggested_quantity": 10.0}, want: plugincaps.ReorderAdvice{Level: 5, SuggestedQuantity: 10}},
		"no quantity for a shelf": {facts: shelf, output: map[string]any{"reorder": true}, want: plugincaps.ReorderAdvice{Level: 5, SuggestedQuantity: 16}},
		"a full shelf":            {facts: full, output: map[string]any{"reorder": true, "suggested_quantity": 10.0}, want: plugincaps.ReorderAdvice{Level: 5}},
		"a full shelf called low": {facts: full, output: map[string]any{"reorder": true, "low_stock_level": 50.0}, want: plugincaps.ReorderAdvice{Level: 50, HeldBack: true}},
		"the platform's":          {facts: shelf, source: "platform", output: map[string]any{"reorder": true, "suggested_quantity": 30.0}, want: plugincaps.ReorderAdvice{Level: 5, SuggestedQuantity: 30}},
	} {
		exec := &reorderRuleExecutor{output: tc.output, source: tc.source, err: tc.err}
		runner.Register(exec)
		got, _ := tc.facts.decide(context.Background())
		runner.Register(nil)
		if got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
		if in := exec.inputs[0]; in["warehouse_max_stock"] != tc.facts.warehouseMax || in["on_hand"] != tc.facts.onHand {
			t.Errorf("%s: asked with %v", name, in)
		}
	}
}
