package workflow

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestTemplateMatchesTag(t *testing.T) {
	tpl := wftypes.WorkflowTemplate{Tags: []string{"operations-blueprint", "blueprint-active"}}
	if !templateMatchesTag(tpl, "operations-blueprint") {
		t.Fatal("expected exact tag match")
	}
	if templateMatchesTag(tpl, "operations") {
		t.Fatal("prefix without colon should not match")
	}
	if !templateMatchesTag(tpl, "") {
		t.Fatal("empty tag means no filter — all templates pass")
	}
}

func TestWorkflowRequestFromCanvasTemplate(t *testing.T) {
	tpl := &wftypes.WorkflowTemplate{
		ID:          "tpl-ops-1",
		Name:        "Low Stock Blueprint",
		Description: `{"trigger_type":"data_mutation"}`,
		Trigger:     "manual",
		Tags:        []string{"operations-blueprint"},
		Nodes:       []wftypes.Node{{ID: "n1", Type: "manual-trigger"}},
	}
	req := workflowRequestFromCanvasTemplate(tpl, wftypes.InstantiateTemplateRequest{})
	if req.Name != "Low Stock Blueprint" {
		t.Fatalf("name = %q", req.Name)
	}
	if req.Trigger != "manual" || req.Kind != "automation" || req.Status != "draft" {
		t.Fatalf("unexpected workflow defaults: %+v", req)
	}
	if len(req.Tags) != 2 || req.Tags[1] != "from-template:tpl-ops-1" {
		t.Fatalf("tags = %+v", req.Tags)
	}
	if len(req.Nodes) != 1 {
		t.Fatalf("nodes = %+v", req.Nodes)
	}

	custom := workflowRequestFromCanvasTemplate(tpl, wftypes.InstantiateTemplateRequest{Name: "  My Copy  "})
	if custom.Name != "My Copy" {
		t.Fatalf("custom name = %q", custom.Name)
	}
}

func TestMergeTemplateGalleryKeepsBuiltinsAlongsideTeamTemplates(t *testing.T) {
	team := []wftypes.WorkflowTemplate{
		{ID: "tenant-wf:1", Name: "Our onboarding", Tags: []string{"hr"}},
		{ID: "builtin-email", Name: "Team copy of a built-in", Tags: []string{"email"}},
	}
	builtins := []wftypes.WorkflowTemplate{
		{ID: "builtin-email", Name: "Email reply", Tags: []string{"email"}},
		{ID: "builtin-text", Name: "Text formatter", Tags: []string{"text"}},
	}

	got := mergeTemplateGallery(team, builtins, "")
	ids := make([]string, 0, len(got))
	for _, tpl := range got {
		ids = append(ids, tpl.ID)
	}
	want := []string{"tenant-wf:1", "builtin-email", "builtin-text"}
	if len(ids) != len(want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids = %v, want %v", ids, want)
		}
	}
	// The organization's version of a template wins over the built-in with the same id.
	if got[1].Name != "Team copy of a built-in" {
		t.Fatalf("duplicate id should keep the team template, got %q", got[1].Name)
	}

	if filtered := mergeTemplateGallery(team, builtins, " text "); len(filtered) != 1 || filtered[0].ID != "builtin-text" {
		t.Fatalf("tag filter = %+v", filtered)
	}
	if empty := mergeTemplateGallery(nil, builtins, ""); len(empty) != 2 {
		t.Fatalf("built-ins alone = %+v", empty)
	}
}
