package loyalty

import (
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func envLoyalty(nc nodes.NodeContext) (nodes.LoyaltyService, error) {
	if e, ok := nc.Env.(nodes.Env); ok && e.Loyalty != nil {
		return e.Loyalty, nil
	}
	return nil, errors.New("loyalty service is not configured")
}

// --- loyalty-resolve-context ---

type ResolveContextNode struct{}

var resolveContextType = nodes.NodeType{
	ID:          "loyalty-resolve-context",
	Name:        "Resolve loyalty context",
	Type:        "loyalty-resolve-context",
	Category:    nodes.CategoryLogic,
	Description: "Load customer tier and program points rate for loyalty calculation.",
	Icon:        "award",
	Tags:        []string{"Logic", "Loyalty", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Loyalty calculate input", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Enriched loyalty context"},
	},
}

func (ResolveContextNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	loyalty, err := envLoyalty(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	input := nodes.ContextFromInputs(nc)
	ctx, err := loyalty.ResolveLoyaltyContext(nodes.ExecutionContext(nc.Ctx, resolveContextType.ID), input)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"context": ctx}}, nil
}

// --- loyalty-finalize ---

type FinalizeNode struct{}

var finalizeType = nodes.NodeType{
	ID:          "loyalty-finalize",
	Name:        "Finalize loyalty points",
	Type:        "loyalty-finalize",
	Category:    nodes.CategoryLogic,
	Description: "Compute points earned from sale amount and tier multiplier.",
	Icon:        "check-circle",
	Tags:        []string{"Logic", "Loyalty", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Context with amount, multiplier, and tier", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Final loyalty.calculate output"},
	},
}

// pointsDecimals is the precision loyalty points are earned in.
const pointsDecimals = 2

func (FinalizeNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	ctx := nodes.ContextFromInputs(nc)
	amount := nodes.CoerceFloat64(ctx["amount"])
	multiplier, ruled := nodes.ToNumber(ctx["multiplier"])
	if !ruled || multiplier < 0 {
		multiplier = 1
	}
	tier := nodes.CoerceString(ctx["tier"])
	if tier == "" {
		tier = nodes.CoerceString(ctx["customer_tier"])
	}
	if tier == "" {
		tier = "bronze"
	}
	result := map[string]any{
		"points_earned": money.Round(amount*multiplier, pointsDecimals),
		"multiplier":    multiplier,
		"tier":          tier,
	}
	// An earlier step (a program rule) may have fixed the points, at none too.
	// points_fixed tells them from the ones worked out here.
	if fixed, ruled := nodes.ToNumber(ctx["points_earned"]); ruled && fixed >= 0 {
		result["points_earned"] = money.Round(fixed, pointsDecimals)
		result["points_fixed"] = true
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

func init() {
	nodes.Register[ResolveContextNode](resolveContextType)
	nodes.Register[FinalizeNode](finalizeType)
}
