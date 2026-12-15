package workflowsvc

import (
	"context"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A parked run that cannot continue (its workflow was turned off while it
// waited) stops at the step it waited at like an abandoned one: the steps it
// completed keep their record, and the failure is announced and raises
// workflow.run.failed, so the owner hears of it.
func TestResumedRunThatCannotContinueKeepsItsStepsAndIsAnnounced(t *testing.T) {
	nodeList, edges := chain(step("t"), step("wait"), step("next"))
	live := newLiveRun(t, nodeList, edges)
	live.repo.workflows["wf-1"].Enabled = false
	started := time.Now().Add(-time.Hour)
	row := &wftypes.WorkflowExecution{
		ID: "run-parked", WorkflowID: "wf-1", Status: wftypes.StatusExecuting, Mode: wftypes.ExecutionModeManual,
		TenantID: runTenant, CompanyID: runCompany, StartedAt: &started, CreatedAt: started,
		Input: &wftypes.RunInput{StartedBy: "u1", ActingAs: "user:u1"},
		NodeExecutions: []wftypes.NodeExecution{
			{NodeID: "t", Status: wftypes.StatusCompleted, Outputs: map[string]any{"order": "o-1"}},
			{NodeID: "wait", Status: wftypes.StatusWaiting, StartedAt: &started},
			{NodeID: "next", Status: wftypes.StatusSkipped, SkipReason: wftypes.SkipRunWaiting},
		},
	}
	if err := live.repo.CreateExecution(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	if got := live.svc.reserveRunSlots(1); got != 1 {
		t.Fatalf("reserved %d slots", got)
	}
	live.svc.resumeClaimed(context.Background(), wftypes.RunWait{
		ExecutionID: row.ID, TenantID: runTenant, CompanyID: runCompany, NodeID: "wait", ParkedAt: started,
	})

	got := live.repo.stored(row.ID)
	if got.Status != wftypes.StatusError || got.Error != "the workflow was turned off while this run waited" {
		t.Fatalf("run = %s %q, want it failed because the workflow was turned off", got.Status, got.Error)
	}
	steps := map[string]wftypes.NodeExecution{}
	for _, ne := range got.NodeExecutions {
		steps[ne.NodeID] = ne
	}
	if steps["t"].Status != wftypes.StatusCompleted || steps["t"].Outputs["order"] != "o-1" {
		t.Fatalf("completed step = %+v, want its record kept", steps["t"])
	}
	if steps["wait"].Status != wftypes.StatusError || steps["wait"].Error != got.Error {
		t.Fatalf("waiting step = %+v, want it failed with the reason", steps["wait"])
	}
	raised := live.feed.eventsOf(row.ID)
	if len(raised) != 1 || raised[0].Type != RunFailedEvent {
		t.Fatalf("events = %+v, want one %s", raised, RunFailedEvent)
	}
	if busy := len(live.svc.cfg.AsyncSem); busy != 0 {
		t.Fatalf("%d worker slots still held", busy)
	}
}
