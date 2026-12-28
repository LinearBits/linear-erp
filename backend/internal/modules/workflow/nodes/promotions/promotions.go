package promotions

import (
	"errors"
	"maps"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func envPromotions(nc nodes.NodeContext) (nodes.PromotionService, error) {
	if e, ok := nc.Env.(nodes.Env); ok && e.Promotions != nil {
		return e.Promotions, nil
	}
	return nil, errors.New("promotion service is not configured")
}

// --- promotions-evaluate-cart ---

type EvaluateCartNode struct{}

var evaluateCartType = nodes.NodeType{
	ID:          "promotions-evaluate-cart",
	Name:        "Evaluate cart promotions",
	Type:        "promotions-evaluate-cart",
	Category:    nodes.CategoryLogic,
	Description: "Match active promotions against cart lines and apply stack policy.",
	Icon:        "percent",
	Tags:        []string{"Logic", "Promotions", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Cart with items, customer_id, channel", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Cart context with matched promotions"},
	},
}

func (EvaluateCartNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	promos, err := envPromotions(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	input := nodes.ContextFromInputs(nc)
	ctx, err := promos.MatchCartPromotions(nodes.ExecutionContext(nc.Ctx, evaluateCartType.ID), input)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"context": ctx}}, nil
}

// --- promotions-finalize ---

type FinalizeNode struct{}

var finalizeType = nodes.NodeType{
	ID:          "promotions-finalize",
	Name:        "Finalize promotion discounts",
	Type:        "promotions-finalize",
	Category:    nodes.CategoryLogic,
	Description: "Apply the policy caps and build the promotions.apply output. A capped total reduces every promotion's discount in proportion.",
	Icon:        "check-circle",
	Tags:        []string{"Logic", "Promotions", "Sales"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Context with promotions and policy fields", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Final promotions.apply output"},
	},
}

// defaultMaxDiscountPct caps the total discount when the policy step set no
// cap of its own; the sales engine uses the same default.
const defaultMaxDiscountPct = 50

func (FinalizeNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	ctx := nodes.ContextFromInputs(nc)
	decimals := money.Decimals(nodes.CoerceString(ctx["currency"]))
	cartTotal := money.Round(nodes.CoerceFloat64(ctx["cart_total"]), decimals)
	if cartTotal < 0 {
		return nodes.NodeResult{Error: "cart_total cannot be negative"}, nil
	}
	maxPct := float64(defaultMaxDiscountPct)
	if raw, set := ctx["max_total_discount_pct"]; set && raw != nil {
		pct, ok := nodes.ToNumber(raw)
		if !ok || pct < 0 {
			return nodes.NodeResult{Error: "max_total_discount_pct must be a percentage of 0 or more"}, nil
		}
		maxPct = min(pct, 100)
	}
	autoApply := true
	if v := ctx["auto_apply"]; v != nil {
		autoApply = nodes.CoerceBool(v)
	}

	requested := max(money.Round(nodes.CoerceFloat64(ctx["total_discount"]), decimals), 0)
	allowed := 0.0
	if autoApply {
		allowed = min(requested, money.Round(cartTotal*maxPct/100, decimals))
	}
	capped := allowed < requested

	// The context is the upstream node's output: build new lists, never write
	// into it. When the total was reduced, every promotion and line discount
	// is reduced in proportion, so the parts still add up to the total.
	applied := objectList(ctx["applied_promotions"])
	items := objectList(ctx["items"])
	if capped {
		allowedMinor := money.ToMinor(allowed, decimals)
		applied = prorate(applied, allowedMinor, decimals)
		items = prorate(items, allowedMinor, decimals)
	}
	if !autoApply {
		applied = []any{}
	}

	result := map[string]any{
		"items":                  items,
		"applied_promotions":     applied,
		"total_discount":         allowed,
		"requested_discount":     requested,
		"discount_capped":        capped,
		"cart_total":             cartTotal,
		"final_total":            money.Round(cartTotal-allowed, decimals),
		"max_total_discount_pct": maxPct,
		"auto_apply":             autoApply,
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

// objectList reads a list out of the context as a fresh slice in plain JSON
// shape; a missing list is empty.
func objectList(v any) []any {
	list, _ := nodes.NormalizeValue(v).([]any)
	return append([]any{}, list...)
}

// prorate returns entries with their "discount" amounts scaled to add up to
// total (in minor units), split by largest remainder so no unit is lost.
// Entries without a discount are returned as they are.
func prorate(entries []any, total int64, decimals int) []any {
	weights := make([]float64, len(entries))
	discounted := false
	for i, entry := range entries {
		object, _ := entry.(map[string]any)
		if n, ok := nodes.ToNumber(object["discount"]); ok && n > 0 {
			weights[i] = n
			discounted = true
		}
	}
	if !discounted {
		return entries
	}
	shares := money.Allocate(total, weights)
	out := make([]any, len(entries))
	for i, entry := range entries {
		object, ok := entry.(map[string]any)
		if _, has := object["discount"]; !ok || !has {
			out[i] = entry
			continue
		}
		scaled := maps.Clone(object)
		scaled["discount"] = money.FromMinor(shares[i], decimals)
		out[i] = scaled
	}
	return out
}

func init() {
	nodes.Register[EvaluateCartNode](evaluateCartType)
	nodes.Register[FinalizeNode](finalizeType)
}
