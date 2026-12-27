package lifecycle

import (
	"fmt"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowtypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// MaxGraphNodes is the maximum node count allowed in a logic graph.
const MaxGraphNodes = 25

var catalogLogicForkKeys = []string{
	"conditional-fork", "logic:conditional-fork",
	"switch-fork", "logic:switch-fork",
	"conditional-join", "logic:conditional-join",
}

func mergeAllowedKeys(base map[string]bool, extra []string) map[string]bool {
	out := make(map[string]bool, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for _, k := range extra {
		out[k] = true
	}
	return out
}

var pricingResolveAllowedNodes = mergeAllowedKeys(map[string]bool{
	"logic-input":                     true,
	"logic-output":                    true,
	"decision-table":                  true,
	"cel-expression":                  true,
	"conditional-fork":                true,
	"switch-fork":                     true,
	"pricing-get-product-base":        true,
	"pricing-resolve-variant":         true,
	"pricing-apply-price-list":        true,
	"pricing-apply-qty-break":         true,
	"pricing-apply-customer-discount": true,
	"pricing-min-price-guard":         true,
}, catalogLogicForkKeys)

var promotionsApplyAllowedNodes = mergeAllowedKeys(map[string]bool{
	"logic-input":              true,
	"logic-output":             true,
	"decision-table":           true,
	"cel-expression":           true,
	"conditional-fork":         true,
	"switch-fork":              true,
	"promotions-evaluate-cart": true,
	"promotions-finalize":      true,
}, catalogLogicForkKeys)

var loyaltyCalculateAllowedNodes = mergeAllowedKeys(map[string]bool{
	"logic-input":             true,
	"logic-output":            true,
	"decision-table":          true,
	"cel-expression":          true,
	"conditional-fork":        true,
	"switch-fork":             true,
	"loyalty-resolve-context": true,
	"loyalty-finalize":        true,
}, catalogLogicForkKeys)

var processLogicAllowedNodes = mergeAllowedKeys(map[string]bool{
	"logic-input":       true,
	"logic-output":      true,
	"decision-table":    true,
	"logic-wait-signal": true,
	"cel-expression":    true,
	"conditional-fork":  true,
	"switch-fork":       true,
	"conditional-join":  true,
	"switch-join":       true,
}, catalogLogicForkKeys)

func isProcessLogicKey(logicKey string) bool {
	entry := workflowcatalog.EntryByKey(logicKey)
	if entry == nil {
		return false
	}
	if strings.EqualFold(entry.Kind, "process") {
		return true
	}
	return strings.EqualFold(entry.Representation, "process")
}

// AllowedNodeTypesForLogic returns permitted canvas node types for a logic key, or nil when unrestricted.
func AllowedNodeTypesForLogic(logicKey string) map[string]bool {
	switch logicKey {
	case "pricing.resolve":
		return pricingResolveAllowedNodes
	case "promotions.apply":
		return promotionsApplyAllowedNodes
	case "loyalty.calculate":
		return loyaltyCalculateAllowedNodes
	case "approval.route", "pos.session.close":
		return processLogicAllowedNodes
	default:
		if isProcessLogicKey(logicKey) {
			return processLogicAllowedNodes
		}
		return nil
	}
}

// ValidateGraphCEL compiles CEL expressions referenced by graph nodes.
// Bare record fields are accepted, matching studio conditions such as amount > 1000.
func ValidateGraphCEL(graph workflowtypes.WorkflowGraph) error {
	for _, n := range graph.Nodes {
		if n.Type != "cel-expression" {
			continue
		}
		expr := CelExpressionFromNode(n)
		if expr == "" {
			return fmt.Errorf("cel-expression node %q missing expression", n.ID)
		}
		if err := plogic.CompileRecord(expr); err != nil {
			return fmt.Errorf("cel-expression node %q: %w", n.ID, err)
		}
	}
	return nil
}

// CelExpressionFromNode extracts a CEL expression from node metadata or inputs.
func CelExpressionFromNode(n workflowtypes.Node) string {
	if n.Metadata != nil {
		if expr := strings.TrimSpace(n.Metadata["expression"]); expr != "" {
			return expr
		}
	}
	for _, p := range n.Inputs {
		if p.Name == "expression" {
			if v, ok := p.Value.(string); ok {
				return strings.TrimSpace(v)
			}
			return strings.TrimSpace(fmt.Sprint(p.Value))
		}
	}
	return ""
}
