package logic

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// DecisionTableNode evaluates a linked JDM document via zen-go.
type DecisionTableNode struct{}

var decisionTableType = nodes.NodeType{
	ID:          "decision-table",
	Name:        "Decision Table",
	Type:        "decision-table",
	Category:    nodes.CategoryLogic,
	Description: "Evaluates a JDM decision table linked by tableId.",
	Icon:        "table",
	Tags:        []string{"Logic", "Rules", "JDM"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Input object passed to the table", Required: true},
		{Name: "tableId", Type: "string", Description: "Decision table id", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "output", Type: "json", Description: "zen-go evaluation result"},
		{Name: "context", Type: "json", Description: "Input merged with table result"},
		{Name: "trace", Type: "json", Description: "Evaluation trace metadata", Hidden: true},
	},
}

func (DecisionTableNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	request, requestError := resolveDecisionTableNodeRequest(nc)
	if requestError != "" {
		return nodes.NodeResult{Error: requestError}, nil
	}

	jdm, source, loadError := loadDecisionTableNodeJDM(nc.Ctx, nc.Env, request)
	if loadError != "" {
		return nodes.NodeResult{Error: loadError}, nil
	}

	explained, err := plogic.NewZen().ExplainPath(jdm, request.input)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	result := explained.Result
	trace := map[string]any{
		"tableId": request.tableID,
		"source":  source,
		"steps":   explained.Trace,
	}
	if explained.Duration != "" {
		trace["duration"] = explained.Duration
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"output":  result,
		"context": mergeDecisionTableContext(request.input, result),
		"trace":   trace,
	}}, nil
}

func resolveDecisionTableLoader(env any) nodes.DecisionTableLoader {
	if env == nil {
		return nil
	}
	if e, ok := env.(nodes.Env); ok && e.DecisionTables != nil {
		return e.DecisionTables
	}
	if loader, ok := env.(nodes.DecisionTableLoader); ok {
		return loader
	}
	return nil
}

func init() {
	nodes.Register[DecisionTableNode](decisionTableType)
}
