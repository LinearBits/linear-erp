package workflowsvc

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// issueCodes returns the distinct codes of issues, sorted.
func issueCodes(issues []wftypes.GraphIssue) []string {
	var codes []string
	for _, issue := range issues {
		if !slices.Contains(codes, issue.Code) {
			codes = append(codes, issue.Code)
		}
	}
	slices.Sort(codes)
	return codes
}

// A save that succeeds answers with the warnings validation has about the
// definition, in the shape the 422 uses, so the canvas can mark a template
// that cannot compile or a step no trigger reaches without the save failing.
// Before, warnings were only ever visible inside a failed save.
func TestSaveAnswersWithValidationWarnings(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	stray := wftypes.Node{ID: "stray", Type: "receive-scheduled-trigger", Inputs: []wftypes.Parameter{
		{Name: "scheduleExpression", Type: "string", Value: "manual-execution"},
		{Name: "label", Type: "string", Value: "{{ entity.name + }}"},
	}}
	req := scheduledRequest("*/5 * * * *")
	req.Nodes = append(req.Nodes, stray)

	created, err := h.svc.CreateWorkflow(ctx, req)
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if got := issueCodes(created.Issues); !slices.Contains(got, wftypes.IssueInvalidExpression) {
		t.Fatalf("create answered with %v, want the template warning", got)
	}
	var template wftypes.GraphIssue
	for _, issue := range created.Issues {
		if issue.Severity != wftypes.IssueSeverityWarning {
			t.Fatalf("a saved definition carries a %s: %+v", issue.Severity, issue)
		}
		if issue.Code == wftypes.IssueInvalidExpression {
			template = issue
		}
	}
	if template.NodeID != "stray" || template.Field != "label" || template.Message == "" {
		t.Fatalf("template warning = %+v", template)
	}
	// On the wire the warnings sit beside the workflow's own fields.
	var wire struct {
		ID     string               `json:"id"`
		Issues []wftypes.GraphIssue `json:"issues"`
	}
	encoded, _ := json.Marshal(created)
	if err := json.Unmarshal(encoded, &wire); err != nil || wire.ID != created.ID || len(wire.Issues) != len(created.Issues) {
		t.Fatalf("save response = %s (%v)", encoded, err)
	}

	// They describe the answer to a save and are not part of the workflow.
	if stored := h.repo.workflows[created.ID]; stored.Issues != nil {
		t.Fatalf("the warnings were stored: %+v", stored.Issues)
	}
	read, err := h.svc.GetWorkflow(ctx, created.ID)
	if err != nil || read.Issues != nil {
		t.Fatalf("a workflow that is read back carries %+v (%v)", read.Issues, err)
	}
	if encoded, _ := json.Marshal(read); strings.Contains(string(encoded), `"issues"`) {
		t.Fatalf("a read workflow has an issues key: %s", encoded)
	}

	// An update answers the same way, and a clean definition with none.
	stray.Inputs[1].Value = "{{ entity.name + 1 + }}"
	updated, err := h.svc.UpdateWorkflow(ctx, created.ID, wftypes.UpdateWorkflowRequest{
		Name: "Nightly", Version: &created.UpdatedAt, Nodes: append(scheduledRequest("*/5 * * * *").Nodes, stray),
	})
	if err != nil || !slices.Contains(issueCodes(updated.Issues), wftypes.IssueInvalidExpression) {
		t.Fatalf("update answered with %v (%v)", issueCodes(updated.Issues), err)
	}
	clean, err := h.svc.UpdateWorkflow(ctx, created.ID, wftypes.UpdateWorkflowRequest{
		Name: "Nightly", Version: &updated.UpdatedAt, Nodes: scheduledRequest("*/5 * * * *").Nodes,
	})
	if err != nil || len(clean.Issues) != 0 {
		t.Fatalf("a clean definition answered with %+v (%v)", clean.Issues, err)
	}
	if encoded, _ := json.Marshal(clean); strings.Contains(string(encoded), `"issues"`) {
		t.Fatalf("a save without warnings has an issues key: %s", encoded)
	}

	// A definition with an error is still refused, with errors and warnings together.
	broken := append(scheduledRequest("*/5 * * * *").Nodes, stray, wftypes.Node{ID: "ghost", Type: "no-such-step"})
	_, err = h.svc.UpdateWorkflow(ctx, created.ID, wftypes.UpdateWorkflowRequest{Name: "Nightly", Version: &clean.UpdatedAt, Nodes: broken})
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity || appErr.Code != ValidationFailedCode {
		t.Fatalf("error = %v, want a 422 validation failure", err)
	}
	details, _ := appErr.Details.(map[string]any)
	refused, _ := details["issues"].([]wftypes.GraphIssue)
	if codes := issueCodes(refused); !slices.Contains(codes, wftypes.IssueUnknownNodeType) || !slices.Contains(codes, wftypes.IssueInvalidExpression) {
		t.Fatalf("the refusal lists %v", codes)
	}
}
