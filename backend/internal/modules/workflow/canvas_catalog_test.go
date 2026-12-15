package workflow

import (
	"encoding/json"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestTemplateFromRequest asserts the "save current as template" payload maps
// into a persistable template: graph carried through, scope/id/timestamps set
// from context, and nil node/edge slices normalized to non-nil for clean JSONB.
func TestTemplateFromRequest(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	scope := tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"}
	req := wftypes.CreateTemplateRequest{
		Name:        "Onboarding flow",
		Description: "Reusable onboarding starter",
		Icon:        "rocket",
		Tags:        []string{"hr", "starter"},
		Trigger:     wftypes.TriggerManual,
		Nodes: []wftypes.Node{
			{ID: "n1", Name: "Start", Type: "manual-trigger"},
		},
		Edges: []wftypes.Edge{
			{Source: "n1", Target: "n1", SourceOutput: "out", TargetInput: "in"},
		},
	}

	tpl := templateFromRequest(req, scope, "tpl-123", now)

	if tpl.ID != "tpl-123" {
		t.Fatalf("id = %q, want tpl-123", tpl.ID)
	}
	if tpl.Name != req.Name || tpl.Description != req.Description || tpl.Icon != req.Icon {
		t.Fatalf("metadata not mapped: %+v", tpl)
	}
	if tpl.Trigger != wftypes.TriggerManual {
		t.Fatalf("trigger = %q, want %q", tpl.Trigger, wftypes.TriggerManual)
	}
	if len(tpl.Tags) != 2 || tpl.Tags[0] != "hr" || tpl.Tags[1] != "starter" {
		t.Fatalf("tags not mapped: %+v", tpl.Tags)
	}
	if len(tpl.Nodes) != 1 || tpl.Nodes[0].ID != "n1" {
		t.Fatalf("nodes not mapped: %+v", tpl.Nodes)
	}
	if len(tpl.Edges) != 1 || tpl.Edges[0].Source != "n1" {
		t.Fatalf("edges not mapped: %+v", tpl.Edges)
	}
	if tpl.TenantID != "tenant-1" || tpl.CompanyID != "company-1" {
		t.Fatalf("scope not applied: tenant=%q company=%q", tpl.TenantID, tpl.CompanyID)
	}
	if !tpl.CreatedAt.Equal(now) || !tpl.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps not set: created=%v updated=%v", tpl.CreatedAt, tpl.UpdatedAt)
	}

	empty := templateFromRequest(wftypes.CreateTemplateRequest{Name: "Empty"}, scope, "tpl-empty", now)
	if empty.Nodes == nil || empty.Edges == nil {
		t.Fatalf("nil graph not normalized: nodes=%v edges=%v", empty.Nodes, empty.Edges)
	}
}

func TestWorkflowGraphMetadataRoundTrip(t *testing.T) {
	w := wftypes.Workflow{
		ID:     "wf-meta",
		Name:   "Tagged flow",
		Kind:   "automation",
		Status: "draft",
		Tags:   []string{"entity:Product", "inventory"},
		Nodes:  []wftypes.Node{{ID: "n1", Name: "Start", Type: "manual-trigger"}},
		Edges:  []wftypes.Edge{},
	}
	raw, err := json.Marshal(w.Graph())
	if err != nil {
		t.Fatalf("marshal graph: %v", err)
	}

	var loaded wftypes.Workflow
	var graph wftypes.WorkflowGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	loaded.ApplyGraph(graph)

	if len(loaded.Tags) != 2 || loaded.Tags[0] != "entity:Product" {
		t.Fatalf("tags round-trip failed: %+v", loaded.Tags)
	}
	if loaded.Status != "draft" {
		t.Fatalf("status = %q, want draft", loaded.Status)
	}
	if len(loaded.Nodes) != 1 {
		t.Fatalf("nodes not preserved: %+v", loaded.Nodes)
	}
}
