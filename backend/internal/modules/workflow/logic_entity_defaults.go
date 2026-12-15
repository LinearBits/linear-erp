package workflow

import (
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func enrichLogicBundleTags(bundle *workflowbundle.Bundle, logicKey string) {
	if bundle == nil {
		return
	}
	ApplyDefaultEntityTags(&bundle.Graph, logicKey)
	bundle.Tags = workflowcatalog.ResolveBundleTags(bundle.Graph, logicKey)
}

// catalogEntryTags returns the tags the catalog lists a rule with: those of
// the company's draft graph when it has one, resolved exactly as the rule's
// bundle resolves them.
func catalogEntryTags(logicKey string, wf *wftypes.Workflow) []string {
	var graph wftypes.WorkflowGraph
	if wf != nil {
		graph = wf.Graph()
	}
	return workflowcatalog.ResolveBundleTags(graph, logicKey)
}
