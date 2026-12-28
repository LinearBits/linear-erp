package logic

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// LogicInputNode validates and emits the logic entry payload.
type LogicInputNode struct{}

var logicInputType = nodes.NodeType{
	ID:          "logic-input",
	Name:        "Logic input",
	Type:        "logic-input",
	Category:    nodes.CategoryLogic,
	Description: "Entry point for a logic graph; validates input against the catalog schema.",
	Icon:        "log-in",
	Tags:        []string{"Logic", "Framework"},
	Inputs: []nodes.Parameter{
		{Name: "payload", Type: "json", Description: "The record the logic is evaluated for. The runner supplies it; a manual run uses the run parameters.", Hidden: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "payload", Type: "json", Description: "Validated logic input"},
	},
}

func (LogicInputNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	payload := nodes.CoerceMap(nc.Inputs["payload"])
	if payload == nil {
		payload = nodes.CoerceMap(nc.Inputs["value"])
	}
	// Manual/dev runs have no upstream edge into the entry node; seed the payload
	// from the run parameters so logic/decision graphs are runnable end-to-end.
	if payload == nil {
		if env, ok := nc.Env.(nodes.Env); ok && len(env.Parameters) > 0 {
			payload = env.Parameters
		}
	}
	if payload == nil {
		return nodes.NodeResult{Error: "payload must be a JSON object"}, nil
	}

	logicKey := metadataValue(nc, "logicKey")
	if validator := resolveLogicValidator(nc.Env); validator != nil && logicKey != "" {
		if err := validator.ValidateLogicInput(logicKey, payload); err != nil {
			//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
			return nodes.NodeResult{Error: err.Error()}, nil
		}
	}
	return nodes.NodeResult{Outputs: map[string]any{"payload": payload}}, nil
}

func init() {
	nodes.Register[LogicInputNode](logicInputType)
}
