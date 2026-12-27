package graph

import (
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// UsesGraph reports whether a catalog key may execute a hybrid/graph/process workflow.
func UsesGraph(logicKey string) bool {
	entry := workflowcatalog.EntryByKey(logicKey)
	if entry == nil {
		return false
	}
	r := strings.ToLower(entry.Representation)
	return r == "hybrid" || r == "graph" || r == "process"
}

// PrepareExecution wires logic metadata and inputs onto a workflow before
// execution. Every decision-table node evaluates the table its own metadata
// names; nothing is forced onto the nodes from outside.
func PrepareExecution(wf *wftypes.Workflow, logicKey string, input map[string]any) {
	enriched := logicsvc.EnrichLogicTableInput(logicKey, input)
	for i := range wf.Nodes {
		if wf.Nodes[i].Metadata == nil {
			wf.Nodes[i].Metadata = map[string]string{}
		}
		wf.Nodes[i].Metadata["logicKey"] = logicKey
		switch wf.Nodes[i].Type {
		case "logic-input":
			// The caller's record is data: opaque, so text inside it is never
			// read as a {{ }} template.
			wf.Nodes[i].Inputs = []wftypes.Parameter{{Name: "payload", Type: "json", Value: wftypes.Opaque{Value: enriched}}}
		case "decision-table":
			if tableID := wf.Nodes[i].Metadata["tableId"]; tableID != "" {
				// The reference is the one the source bound, not something the
				// author configured: opaque, so it reaches the loader as it is
				// and a {{ }} inside it cannot turn it into another reference.
				wf.Nodes[i].Inputs = []wftypes.Parameter{{Name: "tableId", Type: "string", Value: wftypes.Opaque{Value: tableID}, Hidden: true}}
			}
		}
	}
}

// ExtractOutputs returns zen-engine and logic-output payloads from a completed execution.
func ExtractOutputs(exec *wftypes.WorkflowExecution) (zenOut, logicOut map[string]any) {
	if exec == nil {
		return nil, nil
	}
	nodeByID := map[string]string{}
	if exec.Definition != nil {
		for _, n := range exec.Definition.Nodes {
			nodeByID[n.ID] = n.Type
		}
	}
	for _, ne := range exec.NodeExecutions {
		// The node's result, not its record: the record masks secrets, and a
		// rule answers with what its graph decided.
		outputs := exec.Result(ne)
		if ne.Status != wftypes.StatusCompleted || outputs == nil {
			continue
		}
		nodeType := nodeByID[ne.NodeID]
		switch nodeType {
		case "logic-output":
			if r, ok := outputs["result"].(map[string]any); ok {
				logicOut = r
			}
		case "pricing-min-price-guard":
			if logicOut == nil {
				if r, ok := outputs["result"].(map[string]any); ok {
					logicOut = r
				}
			}
		case "decision-table":
			if o, ok := outputs["output"].(map[string]any); ok {
				zenOut = o
			}
		}
	}
	return zenOut, logicOut
}

// NodeExecutionTrace lists the steps a rule ran, how each one ended and what
// it changed.
func NodeExecutionTrace(logicKey string, exec *wftypes.WorkflowExecution) []map[string]any {
	if exec == nil {
		return nil
	}
	steps := map[string]wftypes.Node{}
	if exec.Definition != nil {
		for _, node := range exec.Definition.Nodes {
			steps[node.ID] = node
		}
	}
	out := make([]map[string]any, 0, len(exec.NodeExecutions))
	for _, ne := range exec.NodeExecutions {
		node := steps[ne.NodeID]
		step := map[string]any{
			"node_id": ne.NodeID,
			"type":    node.Type,
			"title":   workflowlifecycle.StepTitle(logicKey, node.Type, node.Name),
			"status":  ne.Status,
		}
		if ne.Error != "" {
			step["error"] = ne.Error
		}
		if ne.Status == wftypes.StatusCompleted {
			if changed := logicsvc.StepChanges(node.Type, ne.Inputs, ne.Outputs); len(changed) > 0 {
				step["changed"] = changed
			}
		}
		out = append(out, step)
	}
	return out
}
