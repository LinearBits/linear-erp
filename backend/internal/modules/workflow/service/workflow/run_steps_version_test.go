package workflowsvc

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A run read back says which steps it executed, and the workflow read now says
// which it has: equal, the run used the workflow's current steps. Renaming,
// tagging or turning the workflow off and on (each a new updatedAt) leaves
// that so; editing a step does not.
func TestRunStepsVersion_FollowsTheStepsNotTheSaves(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{})
	exec, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated()})
	if err != nil {
		t.Fatalf("ExecuteTrigger: %v", err)
	}
	run, err := svc.GetExecution(userCtx(), exec.ID)
	if err != nil {
		t.Fatalf("GetExecution: %v", err)
	}
	current := func() string {
		t.Helper()
		wf, err := svc.GetWorkflow(userCtx(), "wf-1")
		if err != nil {
			t.Fatalf("GetWorkflow: %v", err)
		}
		return wf.StepsVersion
	}
	if run.StepsVersion == "" || run.StepsVersion != current() {
		t.Fatalf("run steps %q, workflow steps %q: want the same, non-empty", run.StepsVersion, current())
	}

	wf := repo.workflows["wf-1"]
	wf.Name, wf.Tags, wf.Enabled = "Renamed", []string{"crm"}, false
	wf.UpdatedAt = wf.UpdatedAt.Add(time.Hour)
	if run.StepsVersion != current() {
		t.Fatal("a rename, a tag or turning the workflow off marked the run as an older version")
	}

	wf.Nodes = []wftypes.Node{{ID: "n1", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
		{Name: "eventName", Type: "string", Value: "sale.created"},
	}}}
	if run.StepsVersion == current() {
		t.Fatal("an edited step still reads as the steps the run executed")
	}
}
