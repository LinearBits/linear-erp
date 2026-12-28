package logic

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// CELExpressionNode evaluates a CEL formula against the input object.
type CELExpressionNode struct{}

var celExpressionType = nodes.NodeType{
	ID:          "cel-expression",
	Name:        "CEL expression",
	Type:        "cel-expression",
	Category:    nodes.CategoryLogic,
	Description: "Evaluates a CEL expression. The record is bound as input, entity, and each field name.",
	Icon:        "calculator",
	Tags:        []string{"Logic", "Formula"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Input object for the expression", Required: true},
		{Name: "expression", Type: "string", Description: "CEL expression", Required: true, Hidden: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "output", Type: "json", Description: "Expression result"},
	},
}

func (CELExpressionNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	input, err := nodes.ObjectInput(nc.Inputs["input"], "input")
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	if len(input) == 0 {
		if payload := nodes.EventPayload(nc.Env); payload != nil {
			input = payload
		}
	}
	if input == nil {
		return nodes.NodeResult{Error: "input must be a JSON object"}, nil
	}
	expr, _ := nc.Inputs["expression"].(string)
	if expr == "" {
		if nc.Metadata != nil {
			expr = nc.Metadata["expression"]
		}
	}
	if expr == "" {
		return nodes.NodeResult{Error: "expression is required"}, nil
	}

	result, err := plogic.EvalRecord(nc.Ctx, expr, input)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"output": result}}, nil
}

func init() {
	nodes.Register[CELExpressionNode](celExpressionType)
}
