package workflowsvc

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Two steps with one id used to save: the run ordered them as one (or called
// the graph a cycle), so one step silently never ran. Such a graph is refused.
func TestCheckGraph_RefusesDuplicateNodeIDs(t *testing.T) {
	svc, ctx := validationService(t)
	nodes := []wftypes.Node{
		{ID: "t", Type: "receive-vt-event"},
		{ID: "a", Type: "vt-action", Inputs: []wftypes.Parameter{param("to", "a@example.com"), param("body", "one")}},
		{ID: "a", Type: "vt-action", Inputs: []wftypes.Parameter{param("to", "b@example.com"), param("body", "two")}},
	}
	err := svc.CheckGraph(ctx, nodes, []wftypes.Edge{{Source: "t", Target: "a"}})
	if apperr.HTTPStatus(err) != 422 {
		t.Fatalf("err = %v, want a 422", err)
	}
	issues, _ := svc.ValidateGraph(ctx, nodes, nil)
	found := false
	for _, issue := range issues {
		if issue.Code == wftypes.IssueDuplicateNodeID && issue.NodeID == "a" && issue.Severity == wftypes.IssueSeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("issues = %v, want duplicate_node_id on a", issueKeys(issues))
	}
}
