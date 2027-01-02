package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// FindDependencies answers "Where is this used?" for a rule, decision table,
// edge function, entity, or module across all workflows in the caller's scope
// (checking both draft graphs and published revision snapshots).
func (s *Service) FindDependencies(ctx context.Context, kind, id string) (DependencyImpact, error) {
	kind = strings.TrimSpace(strings.ToLower(kind))
	id = strings.TrimSpace(id)
	impact := DependencyImpact{
		Kind:      kind,
		ID:        id,
		Workflows: []DependentWorkflow{},
	}
	if kind == "rule" {
		if entry := workflowcatalog.EntryOrCustomByKey(id); entry != nil {
			impact.Module = entry.Module
			impact.Entities = workflowcatalog.DefaultEntityTypesForKey(id)
		}
	}
	if s.repo == nil {
		return impact, nil
	}

	const pageSize = 200
	var afterTime time.Time
	var afterID string
	for {
		if err := ctx.Err(); err != nil {
			return impact, err
		}
		workflows, err := s.repo.ListWorkflowsAfter(ctx, pageSize, afterTime, afterID)
		if err != nil {
			return impact, err
		}
		var published map[string]*coderevision.Revision
		if s.revs != nil {
			var ids []string
			for _, wf := range workflows {
				if wf.PublishedRevisionID != "" {
					ids = append(ids, wf.PublishedRevisionID)
				}
			}
			published, err = s.revs.CompanyContents(ctx, ids)
			if err != nil {
				return impact, fmt.Errorf("read published workflow versions: %w", err)
			}
		}
		impact.addWorkflows(workflows, published)
		if len(workflows) < pageSize {
			break
		}
		last := &workflows[len(workflows)-1]
		afterTime, afterID = last.UpdatedAt, last.ID
	}
	return impact, nil
}

func (impact *DependencyImpact) addWorkflows(workflows []wftypes.Workflow, published map[string]*coderevision.Revision) {
	kind, id := impact.Kind, impact.ID
	for _, wf := range workflows {
		draftNodes := matchDependency(wf.Nodes, kind, id)
		pubNodes := matchDependency(publishedDependencyNodes(wf, published[wf.PublishedRevisionID]), kind, id)
		if len(draftNodes) == 0 && len(pubNodes) == 0 {
			continue
		}
		seen := make(map[string]bool)
		var nodeIDs []string
		for _, nid := range append(pubNodes, draftNodes...) {
			if !seen[nid] {
				seen[nid] = true
				nodeIDs = append(nodeIDs, nid)
			}
		}
		draftStatus := wf.Status
		if draftStatus == "" {
			if wf.PublishedRevisionID != "" {
				draftStatus = "published"
			} else {
				draftStatus = "draft"
			}
		}
		impact.Workflows = append(impact.Workflows, DependentWorkflow{
			WorkflowID:   wf.ID,
			Name:         wf.Name,
			Enabled:      wf.Enabled,
			DraftStatus:  draftStatus,
			InPublished:  len(pubNodes) > 0,
			InDraft:      len(draftNodes) > 0,
			NodeIDs:      nodeIDs,
			MatchedAs:    kind,
			MatchedValue: id,
		})
	}
}

func publishedDependencyNodes(wf wftypes.Workflow, rev *coderevision.Revision) []wftypes.Node {
	if rev == nil {
		return nil
	}
	type graph struct {
		Nodes []wftypes.Node `json:"nodes"`
	}
	if wf.Kind == "logic" {
		var snapshot struct {
			Graph graph `json:"graph"`
		}
		if rev.ResourceType == coderevision.ResourceLogic && rev.ResourceID == wf.LogicKey && json.Unmarshal(rev.Content, &snapshot) == nil {
			return snapshot.Graph.Nodes
		}
		return nil
	}
	var snapshot graph
	if rev.ResourceType == coderevision.ResourceWorkflow && rev.ResourceID == wf.ID && json.Unmarshal(rev.Content, &snapshot) == nil {
		return snapshot.Nodes
	}
	return nil
}

func matchDependency(nodeList []wftypes.Node, kind, id string) []string {
	if id == "" || len(nodeList) == 0 {
		return nil
	}
	deps := ExtractGraphDependencies(nodeList)
	var hits []string
	switch kind {
	case "rule":
		for _, r := range deps.Rules {
			if r.Key == id {
				hits = append(hits, r.NodeID)
			}
		}
	case "decision_table":
		for _, t := range deps.DecisionTables {
			if t.Key == id {
				hits = append(hits, t.NodeID)
			}
		}
	case "edge_function":
		for _, f := range deps.EdgeFunctions {
			if f.Key == id {
				hits = append(hits, f.NodeID)
			}
		}
	case "entity":
		target := entitypolicy.NormalizeEntity(id)
		for _, e := range deps.Entities {
			if entitypolicy.NormalizeEntity(e.Key) == target {
				hits = append(hits, e.NodeID)
			}
		}
	case "module":
		for _, m := range deps.Modules {
			if m == id {
				hits = append(hits, "module:"+m)
				break
			}
		}
		// Include specific node IDs belonging to that module.
		if len(hits) > 0 {
			entityMod := entityModuleMap()
			var specific []string
			for _, f := range deps.EdgeFunctions {
				if id == edgeFunctionsPluginID {
					specific = append(specific, f.NodeID)
				}
			}
			for _, r := range deps.Rules {
				if entry := workflowcatalog.EntryOrCustomByKey(r.Key); entry != nil && entry.Module == id {
					specific = append(specific, r.NodeID)
				}
			}
			for _, e := range deps.Entities {
				if entityMod[entitypolicy.NormalizeEntity(e.Key)] == id {
					specific = append(specific, e.NodeID)
				}
			}
			for _, ev := range deps.Events {
				if moduleForEvent(ev.EventName) == id {
					specific = append(specific, ev.NodeID)
				}
			}
			if len(specific) > 0 {
				hits = specific
			}
		}
	}
	return hits
}

// WorkflowDependencies returns the dependency manifest for a workflow draft.
func (s *Service) WorkflowDependencies(ctx context.Context, workflowID string) (GraphDependencies, error) {
	wf, err := s.repo.GetWorkflow(ctx, workflowID)
	if err != nil {
		return GraphDependencies{}, err
	}
	return ExtractGraphDependencies(wf.Nodes), nil
}
