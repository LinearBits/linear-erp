package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"

// ConditionalForkNode splits the workflow into two branches based on a boolean
// condition. The 'true' output is taken if the condition is true, 'false'
// otherwise. Only the taken output is emitted.
type ConditionalForkNode struct{}

var conditionalForkType = nodes.NodeType{
	ID:       "conditional-fork",
	Name:     "Conditional Fork",
	Type:     "conditional-fork",
	Category: nodes.CategoryLogic,
	Description: "Splits the workflow into two branches based on a boolean condition. " +
		"The 'true' output is taken if the condition is true, 'false' if false.",
	Icon: "git-branch",
	Tags: []string{"Logic", "Branch", "Fork"},
	Inputs: []nodes.Parameter{
		{Name: "value", Type: "any", Description: "The value to pass to the selected branch.", Required: true},
		{Name: "condition", Type: "boolean", Description: "The boolean condition to evaluate (true → 'true', false → 'false').", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "true", Type: "any", Description: "Output if the condition is true."},
		{Name: "false", Type: "any", Description: "Output if the condition is false."},
	},
}

func (ConditionalForkNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	condRaw, hasCondition := nc.Inputs["condition"]
	if !hasCondition || condRaw == nil {
		return nodes.NodeResult{Error: "Condition input is required."}, nil
	}
	condition := nodes.CoerceBool(condRaw)

	value, hasValue := nc.Inputs["value"]
	if !hasValue || value == nil {
		return nodes.NodeResult{Error: "Value input is required."}, nil
	}

	outputs := map[string]any{}
	if condition {
		outputs["true"] = value
	} else {
		outputs["false"] = value
	}
	return nodes.NodeResult{Outputs: outputs}, nil
}

func init() {
	registerBranchNode[ConditionalForkNode](conditionalForkType)
}
