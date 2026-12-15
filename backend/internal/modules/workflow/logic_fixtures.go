package workflow

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"maps"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

//go:embed logic_fixtures/pricing_resolve.json
var pricingResolveFixturesJSON []byte

//go:embed logic_fixtures/promotions_stack_policy.json
var promotionsStackPolicyFixturesJSON []byte

//go:embed logic_fixtures/loyalty_calculate.json
var loyaltyCalculateFixturesJSON []byte

//go:embed logic_fixtures/loyalty_validate_redemption.json
var loyaltyValidateRedemptionFixturesJSON []byte

//go:embed logic_fixtures/sales_credit_check.json
var salesCreditCheckFixturesJSON []byte

//go:embed logic_fixtures/promotions_apply.json
var promotionsApplyFixturesJSON []byte

//go:embed logic_fixtures/pos_checkout_validate.json
var posCheckoutValidateFixturesJSON []byte

//go:embed logic_fixtures/pos_return_policy.json
var posReturnPolicyFixturesJSON []byte

//go:embed logic_fixtures/approval_route.json
var approvalRouteFixturesJSON []byte

//go:embed logic_fixtures/pos_session_open.json
var posSessionOpenFixturesJSON []byte

//go:embed logic_fixtures/pos_session_close.json
var posSessionCloseFixturesJSON []byte

//go:embed logic_fixtures/pos_overring_policy.json
var posOverringPolicyFixturesJSON []byte

//go:embed logic_fixtures/sales_discount_approval.json
var salesDiscountApprovalFixturesJSON []byte

// logicGoldenFixture is a platform reference case of a logic key. The same
// cases are the named scenarios the rule editor's test panel offers (exported
// to the studio by TestLogicScenariosFrontendFixture): Label and Description
// say in English what the case is and what the platform template answers, and
// Templates holds what a built-in variant answers instead, by variant id.
type logicGoldenFixture struct {
	Name        string                    `json:"name"`
	Label       string                    `json:"label,omitempty"`
	Description string                    `json:"description,omitempty"`
	Input       map[string]any            `json:"input"`
	Expected    map[string]any            `json:"expected"`
	Templates   map[string]map[string]any `json:"templates,omitempty"`
}

func goldenFixturesFor(logicKey string) ([]logicGoldenFixture, error) {
	if raw, ok := embeddedGoldenFixtureJSON[logicKey]; ok {
		return unmarshalGoldenFixtures(raw)
	}
	ext, err := logicdefaults.ExtendedGoldenFixtures(logicKey)
	if err != nil {
		return nil, err
	}
	if len(ext) == 0 {
		return nil, nil
	}
	out := make([]logicGoldenFixture, len(ext))
	for i, fx := range ext {
		out[i] = logicGoldenFixture{
			Name: fx.Name, Label: fx.Label, Description: fx.Description,
			Input: fx.Input, Expected: fx.Expected, Templates: fx.Templates,
		}
	}
	return out, nil
}

// runLogicGoldenFixtures evaluates the platform reference cases of a logic key
// against the bundle itself: its graph when the rule runs a graph, else its own
// table. Decision-table nodes evaluate the bundle's tables, so the result says
// what this bundle answers, not what the platform default would.
func (s *Service) runLogicGoldenFixtures(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle) error {
	fixtures, err := goldenFixturesFor(logicKey)
	if err != nil {
		return err
	}
	if len(fixtures) == 0 {
		return nil
	}
	for _, fx := range fixtures {
		output, err := s.evaluateGoldenFixtureInput(ctx, logicKey, bundle, fx.Input)
		if err != nil {
			return fmt.Errorf("fixture %q: %w", fx.Name, err)
		}
		if err := assertGoldenExpected(fx.Name, fx.Expected, output); err != nil {
			return err
		}
	}
	return nil
}

// evaluateGoldenFixtureInput answers one reference input with the bundle: its
// graph when the rule runs a graph, else its own table.
func (s *Service) evaluateGoldenFixtureInput(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle, raw map[string]any) (map[string]any, error) {
	input := enrichLogicTableInput(logicKey, raw)
	if catalogUsesGraph(logicKey) && len(bundle.Graph.Nodes) > 0 && s.exec != nil {
		return s.runGoldenFixtureViaGraph(ctx, logicKey, bundle, input)
	}
	return s.runGoldenFixtureViaTable(ctx, logicKey, bundle, input)
}

func (s *Service) runGoldenFixtureViaTable(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle, input map[string]any) (map[string]any, error) {
	if len(bundle.Tables) == 0 {
		return nil, fmt.Errorf("no decision table to evaluate for %q", logicKey)
	}
	zenOut, err := plogic.NewZen().Evaluate(bundle.Tables[0].Content, input)
	if err != nil {
		return nil, err
	}
	return s.mapLogicOutput(ctx, logicKey, input, zenOut)
}

func (s *Service) runGoldenFixtureViaGraph(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle, input map[string]any) (map[string]any, error) {
	// The run writes inputs and metadata onto the nodes; work on a copy so the
	// bundle (which may be snapshotted for publish next) stays as stored.
	nodes := make([]wftypes.Node, len(bundle.Graph.Nodes))
	for i, node := range bundle.Graph.Nodes {
		node.Metadata = maps.Clone(node.Metadata)
		nodes[i] = node
	}
	wf := &wftypes.Workflow{
		ID:    "golden-fixture",
		Name:  logicKey,
		Nodes: nodes,
		Edges: bundle.Graph.Edges,
	}
	prepareLogicGraphExecution(wf, logicKey, input)
	env, err := s.goldenFixtureEnv(ctx, logicKey, input)
	if err != nil {
		return nil, err
	}
	env.DecisionTables = bundleTableLoader(bundle.Tables)
	exec, err := s.exec.ExecuteWithEnv(ctx, wf, env)
	if err != nil {
		return nil, err
	}
	// A wait step ends an evaluation without failing it (see executeLogicGraph).
	if exec == nil || exec.Status == wftypes.StatusError && !exec.StoppedAtWait() {
		msg := "logic graph execution failed"
		if exec != nil && exec.Error != "" {
			msg = exec.Error
		}
		return nil, errors.New(msg)
	}
	return s.logicGraphOutput(ctx, logicKey, input, exec)
}

// bundleTableLoader serves a bundle's own tables to its decision-table nodes.
// A node that names no stored table evaluates the bundle's first table.
type bundleTableLoader []decisiontable.DecisionTable

func (tables bundleTableLoader) DecisionTableJDM(_ context.Context, tableID string) ([]byte, error) {
	for _, table := range tables {
		if table.ID == tableID {
			return table.Content, nil
		}
	}
	if decisiontable.IsSyntheticTableID(tableID) && len(tables) > 0 {
		return tables[0].Content, nil
	}
	return nil, fmt.Errorf("decision table %q is not a table of this rule", tableID)
}
