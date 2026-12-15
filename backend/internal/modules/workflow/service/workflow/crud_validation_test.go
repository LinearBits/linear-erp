package workflowsvc

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestWorkflowIDValidation_CRUDMethods(t *testing.T) {
	svc, repo := newExtendedTestService(t)
	ctx := extendedCtx()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Name: "Flow"}

	checkErr := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "workflow id is required") {
			t.Fatalf("expected workflow id validation error, got %v", err)
		}
	}

	_, err := svc.GetWorkflow(ctx, "")
	checkErr(err)
	_, err = svc.UpdateWorkflow(ctx, "", wftypes.UpdateWorkflowRequest{})
	checkErr(err)
	_, err = svc.SetEnabled(ctx, "", true, nil)
	checkErr(err)
	checkErr(svc.DeleteWorkflow(ctx, ""))
	_, err = svc.ExecuteTestAsync(ctx, "", nil)
	checkErr(err)
	_, err = svc.ExecuteAsync(ctx, "", nil)
	checkErr(err)
	_, err = svc.ExecuteTrigger(ctx, "", nodes.Env{})
	checkErr(err)
	_, err = svc.ExecuteTriggerAsync(ctx, "", nodes.Env{})
	checkErr(err)
}

// A workflow's name and description are bounded on create and on update.
func TestWorkflowNameAndDescriptionAreBounded(t *testing.T) {
	if err := validateWorkflowText(strings.Repeat("n", maxWorkflowNameRunes), strings.Repeat("d", maxWorkflowDescriptionRunes)); err != nil {
		t.Fatalf("text at the limits was refused: %v", err)
	}
	// Counted in characters, not bytes: an Arabic name of 200 letters fits.
	if err := validateWorkflowText(strings.Repeat("ع", maxWorkflowNameRunes), ""); err != nil {
		t.Fatalf("an Arabic name at the limit was refused: %v", err)
	}
	if err := validateWorkflowText(strings.Repeat("n", maxWorkflowNameRunes+1), ""); err == nil {
		t.Fatal("an over-long name was accepted")
	}
	if err := validateWorkflowText("ok", strings.Repeat("d", maxWorkflowDescriptionRunes+1)); err == nil {
		t.Fatal("an over-long description was accepted")
	}
}
