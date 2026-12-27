package logic

import (
	"encoding/json"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// GraphDecisionPath is the decision path of a graph rule: the steps of every
// decision table the graph ran, in the order it ran them. A step's id is the
// graph node's id and the table step's id joined by "/", and its name starts
// with the graph node's name, so steps of two tables never read alike. The
// request and response of each table are left out.
func GraphDecisionPath(graph wftypes.WorkflowGraph, exec *wftypes.WorkflowExecution) []DecisionPathStep {
	if exec == nil {
		return nil
	}
	names := make(map[string]string, len(graph.Nodes))
	for _, node := range graph.Nodes {
		names[node.ID] = node.Name
	}
	var out []DecisionPathStep
	for _, ne := range exec.NodeExecutions {
		if ne.Status == wftypes.StatusCompleted {
			out = appendTablePath(out, ne.NodeID, names[ne.NodeID], ne.Outputs)
		}
	}
	return out
}

// processDecisionPath is GraphDecisionPath of a process run, whose steps are in
// the order they ran.
func processDecisionPath(ordered []wftypes.Node, outputs map[string]map[string]any) []DecisionPathStep {
	var out []DecisionPathStep
	for _, node := range ordered {
		out = appendTablePath(out, node.ID, node.Name, outputs[node.ID])
	}
	return out
}

func appendTablePath(path []DecisionPathStep, nodeID, name string, outputs map[string]any) []DecisionPathStep {
	trace, _ := outputs["trace"].(map[string]any)
	for _, step := range DecisionPath(tableTraceSteps(trace["steps"])) {
		if step.Type == "inputNode" || step.Type == "outputNode" {
			continue
		}
		step.NodeID = nodeID + "/" + step.NodeID
		if name != "" {
			step.Name = name + " · " + step.Name
		}
		step.Order = len(path)
		path = append(path, step)
	}
	return path
}

// tableTraceSteps reads the steps a decision-table node reported: as it produced
// them, or as they read back from a stored run.
func tableTraceSteps(raw any) []plogic.TraceStep {
	switch steps := raw.(type) {
	case nil:
		return nil
	case []plogic.TraceStep:
		return steps
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var steps []plogic.TraceStep
	if json.Unmarshal(encoded, &steps) != nil {
		return nil
	}
	return steps
}
