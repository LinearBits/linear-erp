package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"

// ConditionalJoinNode joins two mutually exclusive branches ('true' and
// 'false') into a single flow, emitting the value from whichever branch was
// active. It errors if both or neither are provided.
type ConditionalJoinNode struct{}

var conditionalJoinType = nodes.NodeType{
	ID:       "conditional-join",
	Name:     "Conditional Join",
	Type:     "conditional-join",
	Category: nodes.CategoryLogic,
	Description: "Joins two mutually exclusive branches ('true' and 'false') into a single flow. " +
		"Emits the value from the active branch. Errors if both or neither are provided.",
	Icon: "git-merge",
	Tags: []string{"Logic", "Branch", "Join"},
	Inputs: []nodes.Parameter{
		{Name: "true", Type: "any", Description: "Value from the 'true' branch of a Conditional Fork."},
		{Name: "false", Type: "any", Description: "Value from the 'false' branch of a Conditional Fork."},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "any", Description: "The value from whichever branch was active."},
	},
}

func (ConditionalJoinNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	trueValue, hasTrue := present(nc.Inputs, "true")
	falseValue, hasFalse := present(nc.Inputs, "false")

	if !hasTrue && !hasFalse {
		return nodes.NodeResult{Error: "ConditionalJoin node requires exactly one input, but neither 'true' nor 'false' was provided. This suggests an error in the workflow design."}, nil
	}
	if hasTrue && hasFalse {
		return nodes.NodeResult{Error: "ConditionalJoin node requires exactly one input, but both 'true' and 'false' were provided. This violates the exclusive join condition."}, nil
	}

	result := falseValue
	if hasTrue {
		result = trueValue
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

// present reports whether key exists in inputs with a non-null value.
func present(inputs map[string]any, key string) (any, bool) {
	v, ok := inputs[key]
	if !ok || v == nil {
		return nil, false
	}
	return v, true
}

func init() {
	registerBranchNode[ConditionalJoinNode](conditionalJoinType)
}
