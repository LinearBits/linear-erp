package workflow

import (
	"context"
	"encoding/json"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/loyalty"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/pricing"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/promotions"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/tax"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubPricingService struct {
	basePrice float64
}

func (s stubPricingService) GetProductBase(_ context.Context, productID string) (float64, map[string]any, float64, error) {
	price := s.basePrice
	if price <= 0 {
		price = 10
	}
	return price, map[string]any{"id": productID}, 0, nil
}

func (s stubPricingService) ResolveVariantCatalogPrice(_ context.Context, _ map[string]any, _ string) (float64, error) {
	price := s.basePrice
	if price <= 0 {
		price = 10
	}
	return price, nil
}

func (s stubPricingService) ApplyPriceList(_ context.Context, _, _, _ string, basePrice float64) (float64, string, bool, error) {
	return basePrice, "base_price", false, nil
}

func (s stubPricingService) ApplyPriceListWithContext(_ context.Context, _ map[string]any, basePrice float64) (float64, string, bool, error) {
	return s.ApplyPriceList(context.Background(), "", "", "", basePrice)
}

func (s stubPricingService) ApplyQuantityBreak(_ context.Context, _ string, _, currentPrice float64) (float64, bool, error) {
	return currentPrice, false, nil
}

func (s stubPricingService) ApplyCustomerDiscount(_ context.Context, _ map[string]any, currentPrice float64) (float64, string, bool, error) {
	return currentPrice, "", false, nil
}

type stubDecisionTableLoader struct {
	jdm []byte
}

func (l stubDecisionTableLoader) DecisionTableJDM(_ context.Context, _ string) ([]byte, error) {
	return l.jdm, nil
}

func TestExecutePlatformPricingGraph_HybridGoldenFixtures(t *testing.T) {
	g, ok := platformDefaultGraph("pricing.resolve")
	if !ok {
		t.Fatal("missing platform graph")
	}
	if len(logicdefaults.PricingQtyBreaksJDM) == 0 {
		t.Fatal("missing platform qty-break JDM")
	}

	fixtures, err := goldenFixturesFor("pricing.resolve")
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("expected golden fixtures")
	}

	env := nodes.Env{
		Pricing:        stubPricingService{},
		DecisionTables: stubDecisionTableLoader{jdm: logicdefaults.PricingQtyBreaksJDM},
	}
	exec := NewExecutor(nodes.Default, env)
	ctx := context.Background()

	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.Name, func(t *testing.T) {
			input := enrichLogicTableInput("pricing.resolve", fx.Input)
			wf := &wftypes.Workflow{
				ID:    "test-graph",
				Name:  "pricing.resolve",
				Nodes: g.Nodes,
				Edges: g.Edges,
			}
			prepareLogicGraphExecution(wf, "pricing.resolve", input)

			run, err := exec.ExecuteWithEnv(ctx, wf, env)
			if err != nil {
				t.Fatalf("execute graph: %v", err)
			}
			if run == nil || run.Status == wftypes.StatusError {
				msg := ""
				if run != nil {
					msg = run.Error
				}
				t.Fatalf("graph failed: %s", msg)
			}

			_, logicOut := extractGraphOutputs(run)
			if logicOut == nil {
				t.Fatal("graph produced no logic-output result")
			}
			if err := assertGoldenExpected(fx.Name, fx.Expected, logicOut); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExecutePlatformPromotionsGraph_PolicyFixtures(t *testing.T) {
	g, ok := platformDefaultGraph("promotions.apply")
	if !ok {
		t.Fatal("missing platform graph")
	}
	if len(logicdefaults.PromotionsApplyJDM) == 0 {
		t.Fatal("missing platform apply policy JDM")
	}

	fixtures, err := goldenFixturesFor("promotions.apply")
	if err != nil {
		t.Fatal(err)
	}

	env := nodes.Env{
		Promotions:     stubPromotionService{},
		DecisionTables: stubDecisionTableLoader{jdm: logicdefaults.PromotionsApplyJDM},
	}
	exec := NewExecutor(nodes.Default, env)
	ctx := context.Background()

	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.Name, func(t *testing.T) {
			input := enrichLogicTableInput("promotions.apply", fx.Input)
			wf := &wftypes.Workflow{
				ID:    "test-graph",
				Name:  "promotions.apply",
				Nodes: g.Nodes,
				Edges: g.Edges,
			}
			prepareLogicGraphExecution(wf, "promotions.apply", input)

			run, err := exec.ExecuteWithEnv(ctx, wf, env)
			if err != nil {
				t.Fatalf("execute graph: %v", err)
			}
			if run == nil || run.Status == wftypes.StatusError {
				msg := ""
				if run != nil {
					msg = run.Error
				}
				t.Fatalf("graph failed: %s", msg)
			}

			_, logicOut := extractGraphOutputs(run)
			if logicOut == nil {
				t.Fatal("graph produced no logic-output result")
			}
			if err := assertGoldenExpected(fx.Name, fx.Expected, logicOut); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The platform row the server writes at boot for promotions.apply (what every
// company without its own rule runs) produces the sale totals it declares.
func TestPlatformPromotionsGraphProducesItsDeclaredOutput(t *testing.T) {
	templates, err := platformLogicTemplateRows()
	if err != nil {
		t.Fatal(err)
	}
	for _, template := range templates {
		if template.LogicKey != "promotions.apply" || template.VariantKey != "" {
			continue
		}
		var graph wftypes.WorkflowGraph
		if err := json.Unmarshal(template.GraphData, &graph); err != nil {
			t.Fatal(err)
		}
		input := map[string]any{"cart_total": 30.0, "channel": "pos", "item_count": 1.0}
		workflow := &wftypes.Workflow{
			ID: "seeded-promotions", Name: "promotions.apply", Nodes: graph.Nodes, Edges: graph.Edges,
		}
		prepareLogicGraphExecution(workflow, "promotions.apply", input)
		env := nodes.Env{
			Promotions: stubPromotionService{}, DecisionTables: stubDecisionTableLoader{jdm: logicdefaults.PromotionsApplyJDM},
		}
		run, err := NewExecutor(nodes.Default, env).ExecuteWithEnv(context.Background(), workflow, env)
		if err != nil {
			t.Fatal(err)
		}
		if run == nil || run.Status == wftypes.StatusError {
			t.Fatalf("platform promotions graph failed: %+v", run)
		}
		_, output := extractGraphOutputs(run)
		if output == nil || output["total_discount"] == nil || output["final_total"] == nil {
			t.Fatalf("platform promotions graph omitted sale totals: %+v", output)
		}
		return
	}
	t.Fatal("the promotions.apply platform row was not found")
}

type stubPromotionService struct{}

func (stubPromotionService) MatchCartPromotions(_ context.Context, input map[string]any) (map[string]any, error) {
	cartTotal := toFloat64(input["cart_total"])
	if cartTotal == 0 {
		if rawItems, ok := input["items"].([]any); ok {
			for _, raw := range rawItems {
				if item, ok := raw.(map[string]any); ok {
					cartTotal += toFloat64(item["quantity"]) * toFloat64(item["unit_price"])
				}
			}
		}
	}
	return map[string]any{
		"items":              input["items"],
		"applied_promotions": []any{},
		"total_discount":     0.0,
		"cart_total":         cartTotal,
		"item_count":         toFloat64(input["item_count"]),
		"channel":            input["channel"],
		"customer_group_id":  input["customer_group_id"],
		"customer_group":     input["customer_group"],
	}, nil
}

func (stubPromotionService) ApplyPromotions(_ context.Context, req plugincaps.ApplyPromotionsRequest) (*plugincaps.ApplyPromotionsResponse, error) {
	return &plugincaps.ApplyPromotionsResponse{
		CartTotal:  req.Total,
		FinalTotal: req.Total,
	}, nil
}

func (stubPromotionService) ListPriceLists(_ context.Context, _ int) ([]map[string]any, error) {
	return nil, nil
}

func (stubPromotionService) ListPromotions(_ context.Context, _ int) ([]map[string]any, error) {
	return nil, nil
}

func (stubPromotionService) ListCoupons(_ context.Context, _ int) ([]map[string]any, error) {
	return nil, nil
}

func TestExecutePlatformLoyaltyGraph_GoldenFixtures(t *testing.T) {
	g, ok := platformDefaultGraph("loyalty.calculate")
	if !ok {
		t.Fatal("missing platform graph")
	}
	if len(logicdefaults.LoyaltyCalculateJDM) == 0 {
		t.Fatal("missing platform tier multiplier JDM")
	}

	fixtures, err := goldenFixturesFor("loyalty.calculate")
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("expected golden fixtures")
	}

	env := nodes.Env{
		Loyalty:        stubLoyaltyService{},
		DecisionTables: stubDecisionTableLoader{jdm: logicdefaults.LoyaltyCalculateJDM},
	}
	exec := NewExecutor(nodes.Default, env)
	ctx := context.Background()

	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.Name, func(t *testing.T) {
			input := enrichLogicTableInput("loyalty.calculate", fx.Input)
			wf := &wftypes.Workflow{
				ID:    "test-graph",
				Name:  "loyalty.calculate",
				Nodes: g.Nodes,
				Edges: g.Edges,
			}
			prepareLogicGraphExecution(wf, "loyalty.calculate", input)

			run, err := exec.ExecuteWithEnv(ctx, wf, env)
			if err != nil {
				t.Fatalf("execute graph: %v", err)
			}
			if run == nil || run.Status == wftypes.StatusError {
				msg := ""
				if run != nil {
					msg = run.Error
				}
				t.Fatalf("graph failed: %s", msg)
			}

			_, logicOut := extractGraphOutputs(run)
			if logicOut == nil {
				t.Fatal("graph produced no logic-output result")
			}
			if err := assertGoldenExpected(fx.Name, fx.Expected, logicOut); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type stubLoyaltyService struct{}

func (stubLoyaltyService) ResolveLoyaltyContext(_ context.Context, input map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(input)+3)
	for k, v := range input {
		out[k] = v
	}
	if _, ok := out["channel"]; !ok || out["channel"] == "" {
		out["channel"] = "pos"
	}
	if _, ok := out["customer_tier"]; !ok || out["customer_tier"] == "" {
		out["customer_tier"] = "bronze"
	}
	out["points_rate"] = 1.0
	return out, nil
}
