package lifecycle

import (
	"errors"
	"testing"

	workflowtypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestAllowedNodeTypesForLogic_ProcessKey(t *testing.T) {
	allowed := AllowedNodeTypesForLogic("pos.session.close")
	if allowed == nil {
		t.Fatal("expected process node allowlist for pos.session.close")
	}
	if !allowed["decision-table"] {
		t.Fatal("expected decision-table in process allowlist")
	}
}

func TestValidateGraphCEL_RejectsInvalidExpression(t *testing.T) {
	graph := workflowtypes.WorkflowGraph{
		Nodes: []workflowtypes.Node{
			{
				ID:   "cel1",
				Type: "cel-expression",
				Metadata: map[string]string{
					"expression": "1 + ",
				},
			},
		},
	}
	if err := ValidateGraphCEL(graph); err == nil {
		t.Fatal("expected CEL compile error")
	}
}

func TestValidateGraphCEL_AcceptsValidExpression(t *testing.T) {
	graph := workflowtypes.WorkflowGraph{
		Nodes: []workflowtypes.Node{
			{
				ID:   "cel1",
				Type: "cel-expression",
				Metadata: map[string]string{
					"expression": "1 + 2",
				},
			},
		},
	}
	if err := ValidateGraphCEL(graph); err != nil {
		t.Fatal(err)
	}
}

func TestPublishValidationError_NamesTheFailedChecksAndLeavesTheResponseToTheErrorExit(t *testing.T) {
	report := ValidationReport{Checks: []ValidationCheck{
		{ID: "catalog", Label: "Logic catalog entry exists", Status: StatusPass},
		{ID: "graph_present", Label: "Logic graph present", Status: StatusFail, Detail: "graph has no nodes"},
		{ID: "golden_fixtures", Label: "Golden fixtures", Status: StatusFail},
	}}
	var err error = &PublishValidationError{Report: report}

	if got := err.Error(); got != "publish validation failed: Logic graph present: graph has no nodes; Golden fixtures" {
		t.Fatalf("message = %q", got)
	}
	// The response shape has one owner, the module's error exit. An error that
	// also classified itself would give other responders a second shape.
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		t.Fatalf("the error must not carry its own response mapping, got %+v", appErr)
	}
}
