package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"

// catalogKeyPrefix starts the second id every branching node answers to:
// logic:conditional-fork, logic:switch-fork, logic:conditional-join and
// logic:switch-join. Graphs saved with either id run the same node, and the
// node is listed once.
const catalogKeyPrefix = "logic:"

// registerBranchNode registers a branching node and its catalog key. The key
// is added right after the node so it never depends on the order in which the
// package's files are initialised.
func registerBranchNode[T nodes.ExecutableNode](nodeType nodes.NodeType) {
	nodes.Register[T](nodeType)
	if err := nodes.Default.Alias(catalogKeyPrefix+nodeType.ID, nodeType.ID); err != nil {
		panic(err)
	}
}
