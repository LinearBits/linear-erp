package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type unavailableFixtureCatalog struct {
	stubPricingService
	reads int
}

func (p *unavailableFixtureCatalog) GetProductBase(_ context.Context, productID string) (float64, map[string]any, float64, error) {
	p.reads++
	return 0, nil, 0, fmt.Errorf("product %s not found in tenant catalog", productID)
}

// pricingFixtureService is a service whose live pricing catalog knows no
// product, and the default pricing graph with one company quantity-break table.
func pricingFixtureService(t *testing.T, jdm []byte) (*Service, *unavailableFixtureCatalog, *workflowbundle.Bundle) {
	t.Helper()
	graph, ok := platformDefaultGraph("pricing.resolve")
	if !ok {
		t.Fatal("missing pricing graph")
	}
	live := &unavailableFixtureCatalog{}
	env := nodes.Env{Pricing: live, DecisionTables: stubDecisionTableLoader{jdm: jdm}}
	bundle := &workflowbundle.Bundle{
		Key:    "pricing.resolve",
		Graph:  *graph,
		Tables: []decisiontable.DecisionTable{{ID: "company-qty-breaks", LogicKey: "pricing.resolve", Content: jdm}},
	}
	return &Service{exec: NewExecutor(nodes.Default, env)}, live, bundle
}

func TestPricingGoldenFixturesDoNotRequireTenantCatalog(t *testing.T) {
	s, live, bundle := pricingFixtureService(t, logicdefaults.PricingQtyBreaksJDM)
	if err := s.runLogicGoldenFixtures(t.Context(), "pricing.resolve", bundle); err != nil {
		t.Fatalf("self-contained pricing fixtures: %v", err)
	}
	if live.reads != 0 {
		t.Fatalf("golden fixtures read tenant catalog %d times", live.reads)
	}
	if s.exec.Env().(nodes.Env).Pricing != live {
		t.Fatal("golden fixtures replaced live executor pricing")
	}

	fixtures, err := goldenFixturesFor("pricing.resolve")
	if err != nil {
		t.Fatal(err)
	}
	wf := &wftypes.Workflow{ID: "live-pricing", Name: "pricing.resolve", Nodes: bundle.Graph.Nodes, Edges: bundle.Graph.Edges}
	prepareLogicGraphExecution(wf, "pricing.resolve", fixtures[0].Input)
	run, err := s.exec.ExecuteWithEnv(t.Context(), wf, s.exec.Env())
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != wftypes.StatusError || !strings.Contains(run.Error, "not found in tenant catalog") || live.reads != 1 {
		t.Fatalf("live execution must retain catalog lookup: status=%s error=%s reads=%d", run.Status, run.Error, live.reads)
	}
}

func TestPricingGoldenFixturesEvaluateTheBundleTable(t *testing.T) {
	brokenJDM := []byte(strings.ReplaceAll(string(logicdefaults.PricingQtyBreaksJDM), "base_price * 0.975", "1.00"))
	if string(brokenJDM) == string(logicdefaults.PricingQtyBreaksJDM) {
		t.Fatal("quantity-break test did not alter the configured rule")
	}
	// The executor's own loader would serve the intact platform table.
	s, live, bundle := pricingFixtureService(t, logicdefaults.PricingQtyBreaksJDM)
	bundle.Tables[0].Content = brokenJDM

	tests := []struct {
		name    string
		nodeRef string
	}{
		{name: "node names the company table", nodeRef: "company-qty-breaks"},
		{name: "node carries the template placeholder", nodeRef: decisiontable.PlatformDefaultTableID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := range bundle.Graph.Nodes {
				if bundle.Graph.Nodes[i].Type == "decision-table" {
					bundle.Graph.Nodes[i].Metadata = map[string]string{"tableId": tt.nodeRef}
				}
			}
			err := s.runLogicGoldenFixtures(t.Context(), "pricing.resolve", bundle)
			if err == nil || !strings.Contains(err.Error(), "retail_qty_10") {
				t.Fatalf("the changed company table must fail its quantity-break case, got %v", err)
			}
		})
	}
	if live.reads != 0 {
		t.Fatalf("broken rule test read tenant catalog %d times", live.reads)
	}
}

func TestGoldenFixtureRunLeavesTheBundleGraphAsStored(t *testing.T) {
	s, _, bundle := pricingFixtureService(t, logicdefaults.PricingQtyBreaksJDM)
	before, err := json.Marshal(bundle.Graph)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runLogicGoldenFixtures(t.Context(), "pricing.resolve", bundle); err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(bundle.Graph)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("a fixture run wrote its inputs into the bundle graph; the publish snapshot would carry them")
	}
}
