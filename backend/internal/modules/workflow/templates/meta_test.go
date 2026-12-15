package templates_test

import (
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/templates"
)

func TestWorkflowTemplateKind(t *testing.T) {
	if templates.WorkflowTemplateKind("approval", nil) != "approval" {
		t.Fatal("category approval should map to approval kind")
	}
	data := json.RawMessage(`{"kind":"approval","steps":[]}`)
	if templates.WorkflowTemplateKind("", data) != "approval" {
		t.Fatal("data kind approval should map to approval kind")
	}
	if templates.WorkflowTemplateKind("", json.RawMessage(`{"nodes":[]}`)) != "graph" {
		t.Fatal("graph payload should map to graph kind")
	}
}
