package workflow

import (
	"context"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

// CanvasEvaluateLayout adapts canvas layout requests to the service layout evaluator.
func (s *Service) CanvasEvaluateLayout(ctx context.Context, req workflowcanvas.LayoutEvaluateRequest) (workflowcanvas.LayoutEvaluateResponse, error) {
	svcReq := workflowsvc.LayoutEvaluateRequest{
		Direction: req.Direction,
		NodeSep:   req.NodeSep,
		RankSep:   req.RankSep,
	}
	svcReq.Nodes = make([]workflowsvc.LayoutEvaluateNode, len(req.Nodes))
	for i, n := range req.Nodes {
		svcReq.Nodes[i] = workflowsvc.LayoutEvaluateNode{
			ID:     n.ID,
			Width:  n.Width,
			Height: n.Height,
			Position: workflowsvc.LayoutPosition{
				X: n.Position.X,
				Y: n.Position.Y,
			},
		}
	}
	svcReq.Edges = make([]workflowsvc.LayoutEvaluateEdge, len(req.Edges))
	for i, e := range req.Edges {
		svcReq.Edges[i] = workflowsvc.LayoutEvaluateEdge{Source: e.Source, Target: e.Target}
	}

	res, err := s.EvaluateLayout(ctx, svcReq)
	if err != nil {
		return workflowcanvas.LayoutEvaluateResponse{}, err
	}

	out := workflowcanvas.LayoutEvaluateResponse{
		Nodes: make([]workflowcanvas.LayoutEvaluateNode, len(res.Nodes)),
	}
	for i, n := range res.Nodes {
		out.Nodes[i] = workflowcanvas.LayoutEvaluateNode{
			ID:     n.ID,
			Width:  n.Width,
			Height: n.Height,
			Position: workflowcanvas.Position{
				X: n.Position.X,
				Y: n.Position.Y,
			},
		}
	}
	return out, nil
}
