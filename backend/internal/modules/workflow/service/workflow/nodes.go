package workflowsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// NodeTypes returns the node catalog: every registered type.
func (s *Service) NodeTypes(context.Context) []nodes.NodeType {
	return nodes.Default.Types()
}

// NotifyScheduleChange notifies the scheduler hook after workflow graph changes.
func (s *Service) NotifyScheduleChange(wf *wftypes.Workflow) {
	if s.cfg.OnScheduleChange == nil {
		return
	}
	expr := wftypes.ScheduleExpression(wf.Nodes)
	remove := wf.Trigger != wftypes.TriggerScheduled || !wf.Enabled || expr == ""
	if remove {
		s.cfg.OnScheduleChange(wf.ID, wf.TenantID, wf.CompanyID, "", true)
		return
	}
	s.cfg.OnScheduleChange(wf.ID, wf.TenantID, wf.CompanyID, expr, false)
}

// ListWorkflowRevisions returns published revisions for a workflow.
func (s *Service) ListWorkflowRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	return s.revs().List(ctx, coderevision.ResourceWorkflow, id, 50)
}

// RollbackWorkflow restores a revision's graph into the draft workflow.
// version is the updatedAt the restore is based on: like every other write, a
// restore over a workflow that changed since then is a conflict.
func (s *Service) RollbackWorkflow(ctx context.Context, workflowID, revisionID string, version time.Time) (*wftypes.Workflow, error) {
	rev, err := s.revs().Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != workflowID {
		return nil, s.notFoundErr()
	}
	var payload struct {
		Name        string         `json:"name"`
		Description *string        `json:"description"`
		Trigger     string         `json:"trigger"`
		Runtime     string         `json:"runtime"`
		Nodes       []wftypes.Node `json:"nodes"`
		Edges       []wftypes.Edge `json:"edges"`
	}
	if err := json.Unmarshal(rev.Content, &payload); err != nil {
		return nil, fmt.Errorf("decode workflow revision %s: %w", revisionID, err)
	}
	req := wftypes.UpdateWorkflowRequest{
		Name:        payload.Name,
		Description: payload.Description,
		Trigger:     payload.Trigger,
		Runtime:     payload.Runtime,
		Nodes:       payload.Nodes,
		Edges:       payload.Edges,
		Version:     &version,
	}
	wf, err := s.StoreWorkflowUpdate(ctx, workflowID, req)
	if err != nil {
		return nil, err
	}
	if live, liveErr := s.publishedOrDraftForTriggers(ctx, wf); liveErr == nil {
		s.NotifyScheduleChange(live)
	}
	s.recordLiveVersion(ctx, wf, fmt.Sprintf("Restored version %d", rev.RevisionNumber))
	return wf, nil
}

func (s *Service) maxWorkflowNodes() int {
	if s.cfg.MaxWorkflowNodes > 0 {
		return s.cfg.MaxWorkflowNodes
	}
	return 500
}

func (s *Service) EvaluateLayout(ctx context.Context, req LayoutEvaluateRequest) (LayoutEvaluateResponse, error) {
	if len(req.Nodes) == 0 {
		return LayoutEvaluateResponse{Nodes: []LayoutEvaluateNode{}}, nil
	}

	direction, nodeSep, rankSep := resolveLayoutSpacing(req)

	// 1. Initialize layers
	layer := make(map[string]int)
	nodesMap := make(map[string]*LayoutEvaluateNode)
	for i := range req.Nodes {
		n := &req.Nodes[i]
		if n.Width <= 0 {
			n.Width = 250
		}
		if n.Height <= 0 {
			n.Height = 100
		}
		layer[n.ID] = 0
		nodesMap[n.ID] = n
	}

	// 2. Relaxation loop to compute layer levels
	numNodes := len(req.Nodes)
	for i := 0; i < numNodes; i++ {
		changed := false
		for _, edge := range req.Edges {
			if _, ok1 := nodesMap[edge.Source]; !ok1 {
				continue
			}
			if _, ok2 := nodesMap[edge.Target]; !ok2 {
				continue
			}

			if layer[edge.Target] < layer[edge.Source]+1 {
				layer[edge.Target] = layer[edge.Source] + 1
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// 3. Find max layer
	maxLayer := 0
	for _, l := range layer {
		if l > maxLayer {
			maxLayer = l
		}
	}

	// 4. Group nodes by layer, in request order: walking the layer map would
	// place the nodes of one layer differently on every call.
	layerNodes := make([][]string, maxLayer+1)
	for i := range req.Nodes {
		id := req.Nodes[i].ID
		if nodesMap[id] != &req.Nodes[i] {
			continue // an id sent twice is laid out once
		}
		layerNodes[layer[id]] = append(layerNodes[layer[id]], id)
	}

	// 5. Calculate layout geometry
	maxWidth := make([]float64, maxLayer+1)
	maxHeight := make([]float64, maxLayer+1)
	for l := 0; l <= maxLayer; l++ {
		for _, id := range layerNodes[l] {
			n := nodesMap[id]
			if n.Width > maxWidth[l] {
				maxWidth[l] = n.Width
			}
			if n.Height > maxHeight[l] {
				maxHeight[l] = n.Height
			}
		}
	}

	// Calculate cumulative offsets
	coordOffset := make([]float64, maxLayer+1)
	coordOffset[0] = 40.0 // Starting margin
	for l := 1; l <= maxLayer; l++ {
		if direction == "LR" {
			coordOffset[l] = coordOffset[l-1] + maxWidth[l-1] + rankSep
		} else {
			coordOffset[l] = coordOffset[l-1] + maxHeight[l-1] + rankSep
		}
	}

	// 6. Assign final positions
	var resultNodes []LayoutEvaluateNode
	for l := 0; l <= maxLayer; l++ {
		numInLayer := len(layerNodes[l])
		if numInLayer == 0 {
			continue
		}

		var totalHeightOrWidth float64
		if direction == "LR" {
			totalHeightOrWidth = (float64(numInLayer) * maxHeight[l]) + (float64(numInLayer-1) * nodeSep)
		} else {
			totalHeightOrWidth = (float64(numInLayer) * maxWidth[l]) + (float64(numInLayer-1) * nodeSep)
		}

		for i, id := range layerNodes[l] {
			n := nodesMap[id]
			var x, y float64

			if direction == "LR" {
				x = coordOffset[l]
				y = float64(i)*(maxHeight[l]+nodeSep) - totalHeightOrWidth/2.0 + 200.0
			} else {
				y = coordOffset[l]
				x = float64(i)*(maxWidth[l]+nodeSep) - totalHeightOrWidth/2.0 + 200.0
			}

			resultNodes = append(resultNodes, LayoutEvaluateNode{
				ID:     n.ID,
				Width:  n.Width,
				Height: n.Height,
				Position: LayoutPosition{
					X: x,
					Y: y,
				},
			})
		}
	}

	return LayoutEvaluateResponse{Nodes: resultNodes}, nil
}
