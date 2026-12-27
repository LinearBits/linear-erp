package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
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

	workflows, err := s.listAllWorkflowsForDeps(ctx)
	if err != nil {
		return impact, err
	}
	for _, wf := range workflows {
		draftNodes := matchDependency(wf.Nodes, kind, id)
		var pubNodes []string
		if wf.PublishedRevisionID != "" && s.revs != nil {
			rev, rErr := s.revs.Get(ctx, wf.PublishedRevisionID)
			if rErr != nil && !apperr.IsNotFound(rErr) {
				return impact, fmt.Errorf("read the published version of %s: %w", wf.Name, rErr)
			}
			if rErr == nil && rev != nil {
				var content struct {
					Nodes []wftypes.Node `json:"nodes"`
				}
				if json.Unmarshal(rev.Content, &content) == nil {
					pubNodes = matchDependency(content.Nodes, kind, id)
				}
			}
		}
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
	return impact, nil
}

func (s *Service) listAllWorkflowsForDeps(ctx context.Context) ([]wftypes.Workflow, error) {
	const pageSize = 200
	var out []wftypes.Workflow
	for page := 1; page <= 25; page++ {
		batch, err := s.repo.ListWorkflows(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < pageSize {
			break
		}
	}
	return out, nil
}

func matchDependency(nodeList []wftypes.Node, kind, id string) []string {
	if id == "" {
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

// unused compile guard ensuring coderevision stays imported when needed.
var _ = coderevision.ResourceWorkflow
