package workflowsvc

func areBackendPortTypesCompatible(from, to string) bool {
	if from == "" || from == "any" || to == "" || to == "any" {
		return true
	}
	if from == "json" || to == "json" {
		return true
	}
	if to == "string" {
		return true
	}
	return from == to
}

func resolveLayoutSpacing(req LayoutEvaluateRequest) (direction string, nodeSep, rankSep float64) {
	direction = req.Direction
	if direction != "LR" && direction != "TB" {
		direction = "LR"
	}
	nodeSep = req.NodeSep
	if nodeSep <= 0 {
		nodeSep = 80
	}
	rankSep = req.RankSep
	if rankSep <= 0 {
		rankSep = 150
	}
	return direction, nodeSep, rankSep
}
