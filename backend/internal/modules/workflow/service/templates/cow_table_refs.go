package templates

import (
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const decisionTableNodeType = "decision-table"

// graphWithCopiedTables returns the template graph for a company copy: a
// decision-table node that pointed at the template's table ("platform-default",
// "tenant-default") now names the copied company table, so the node and the
// table the company edits stay one explicit pair.
func graphWithCopiedTables(graph wftypes.WorkflowGraph, copiedTableIDs []string) wftypes.WorkflowGraph {
	if len(copiedTableIDs) == 0 {
		return graph
	}
	nodes := make([]wftypes.Node, len(graph.Nodes))
	for i, node := range graph.Nodes {
		if node.Type == decisionTableNodeType && decisiontable.IsSyntheticTableID(node.Metadata["tableId"]) {
			metadata := make(map[string]string, len(node.Metadata)+1)
			for key, value := range node.Metadata {
				metadata[key] = value
			}
			metadata["tableId"] = copiedTableIDs[0]
			node.Metadata = metadata
		}
		nodes[i] = node
	}
	graph.Nodes = nodes
	return graph
}
