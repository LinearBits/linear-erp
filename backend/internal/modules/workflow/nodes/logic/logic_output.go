package logic

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// LogicOutputNode validates and passes through the final logic result.
type LogicOutputNode struct{}

var logicOutputType = nodes.NodeType{
	ID:          "logic-output",
	Name:        "Logic output",
	Type:        "logic-output",
	Category:    nodes.CategoryLogic,
	Description: "Exit point for a logic graph; validates output against the catalog schema.",
	Icon:        "log-out",
	Tags:        []string{"Logic", "Framework"},
	Inputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Final logic result", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "The validated logic result"},
	},
}

func (LogicOutputNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	result := nodes.CoerceMap(nc.Inputs["result"])
	if result == nil {
		return nodes.NodeResult{Error: "result must be a JSON object"}, nil
	}

	logicKey := metadataValue(nc, "logicKey")
	if validator := resolveLogicValidator(nc.Env); validator != nil && logicKey != "" {
		if err := validator.ValidateLogicOutput(logicKey, result); err != nil {
			//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
			return nodes.NodeResult{Error: err.Error()}, nil
		}
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

func init() {
	nodes.Register[LogicOutputNode](logicOutputType)
}
