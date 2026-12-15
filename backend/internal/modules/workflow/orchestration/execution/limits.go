package execution

// MaxNodesPerRun is how many steps one run may execute (Settings > Workflow
// shows it among the engine limits).
func MaxNodesPerRun() int { return maxNodesPerRun }

// MaxItemsPerNode is how many items one step may process in a run.
func MaxItemsPerNode() int { return maxItemsPerNode }
