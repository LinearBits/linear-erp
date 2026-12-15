// Package templates holds pure template graph normalization, metadata, and resolver helpers.
package templates

import (
	"encoding/json"
)

type workflowTemplateData struct {
	Kind  string `json:"kind"`
	Steps []struct {
		Order  int    `json:"order"`
		Role   string `json:"role"`
		Action string `json:"action"`
	} `json:"steps"`
}

// WorkflowTemplateKind classifies a workflow starter template payload.
func WorkflowTemplateKind(category string, data json.RawMessage) string {
	if category == "approval" {
		return "approval"
	}
	if len(data) == 0 {
		return "graph"
	}
	var payload workflowTemplateData
	if err := json.Unmarshal(data, &payload); err != nil {
		return "graph"
	}
	if payload.Kind == "approval" {
		return "approval"
	}
	return "graph"
}

// IsApprovalWorkflowTemplate reports whether the template is an approval chain starter.
func IsApprovalWorkflowTemplate(category string, data json.RawMessage) bool {
	return WorkflowTemplateKind(category, data) == "approval"
}
