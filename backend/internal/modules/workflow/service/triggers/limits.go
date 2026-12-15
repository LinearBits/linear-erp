package triggers

// MaxEventChainDepth is how many event-triggered runs may follow from one
// another (Settings > Workflow shows it among the engine limits).
func MaxEventChainDepth() int { return maxWorkflowEventDepth }
