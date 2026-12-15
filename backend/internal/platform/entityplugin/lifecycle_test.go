package entityplugin_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestEntitySpecLifecycleFlowsIntoPromotedManifest(t *testing.T) {
	transitions := []pluginkit.StatusTransition{
		{From: "draft", To: "submitted"},
		{From: "submitted", To: "approved"},
	}
	m := entityplugin.BuildPromotedManifest(entityplugin.Spec{
		ID:    "lifecycle_demo",
		Title: "Lifecycle Demo",
		Entities: []entityplugin.EntitySpec{
			{
				Name:            "DemoReport",
				Table:           "demo_reports",
				AllowedStatuses: []string{"draft", "submitted", "approved"},
				DefaultStatus:   "draft",
				RequiredFields:  []string{"name"},
				Transitions:     transitions,
			},
		},
	})
	if len(m.Entities) != 1 {
		t.Fatalf("Entities len = %d, want 1", len(m.Entities))
	}
	e := m.Entities[0]
	if e.DefaultStatus != "draft" {
		t.Fatalf("DefaultStatus = %q, want draft", e.DefaultStatus)
	}
	if len(e.AllowedStatuses) != 3 {
		t.Fatalf("AllowedStatuses = %#v", e.AllowedStatuses)
	}
	if len(e.RequiredFields) != 1 || e.RequiredFields[0] != "name" {
		t.Fatalf("RequiredFields = %#v", e.RequiredFields)
	}
	if len(e.Transitions) != 2 {
		t.Fatalf("Transitions = %#v", e.Transitions)
	}
}

func TestEntitySpecReadOnlyFlowsIntoManifest(t *testing.T) {
	m := entityplugin.BuildPromotedManifest(entityplugin.Spec{
		ID: "read_only_demo",
		Entities: []entityplugin.EntitySpec{{
			Name: "AuditEntry", Table: "audit_entries", ReadOnly: true,
		}},
	})
	if len(m.Entities) != 1 || !m.Entities[0].ReadOnly {
		t.Fatalf("read-only entity metadata = %#v", m.Entities)
	}
	var actions []string
	for _, permission := range m.Permissions {
		if permission.Resource == entityplugin.ResourceName("AuditEntry") {
			actions = permission.Actions
		}
	}
	if len(actions) != 1 || actions[0] != "view" {
		t.Fatalf("read-only actions = %#v", actions)
	}
}

func TestNormalizeStatusFromSpec(t *testing.T) {
	e := entityplugin.EntitySpec{
		Name:            "Timesheet",
		AllowedStatuses: []string{"draft", "submitted", "approved"},
		DefaultStatus:   "draft",
	}
	data := map[string]any{}
	if err := entityplugin.NormalizeStatusFromSpec(e, data, false); err != nil {
		t.Fatalf("create default: %v", err)
	}
	if data["status"] != "draft" {
		t.Fatalf("status = %v, want draft", data["status"])
	}
	data["status"] = "bogus"
	if err := entityplugin.NormalizeStatusFromSpec(e, data, false); err == nil {
		t.Fatal("expected invalid status error")
	}
	data["status"] = "Submitted"
	if err := entityplugin.NormalizeStatusFromSpec(e, data, true); err != nil {
		t.Fatalf("update normalize: %v", err)
	}
	if data["status"] != "submitted" {
		t.Fatalf("status = %v, want submitted", data["status"])
	}
}

func TestRequireFieldsFromSpec(t *testing.T) {
	e := entityplugin.EntitySpec{RequiredFields: []string{"name", "code"}}
	if err := entityplugin.RequireFieldsFromSpec(e, map[string]any{"name": "x"}, false); err == nil {
		t.Fatal("expected code required")
	}
	data := map[string]any{"name": "  Acme  ", "code": "A1"}
	if err := entityplugin.RequireFieldsFromSpec(e, data, false); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["name"] != "Acme" {
		t.Fatalf("name trimmed = %q", data["name"])
	}
	partial := map[string]any{"code": ""}
	if err := entityplugin.RequireFieldsFromSpec(e, partial, true); err == nil {
		t.Fatal("expected empty code rejected on update")
	}
}
