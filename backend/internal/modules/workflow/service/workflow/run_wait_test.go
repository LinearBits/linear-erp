package workflowsvc

import (
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// The resumed run keeps what its steps did, completes the waiting step with
// the decision (and the request it decided), and leaves the steps it had not
// reached to run.
func TestContinuationCompletesTheWaitingStepWithTheDecision(t *testing.T) {
	started := time.Now().Add(-time.Hour)
	row := &wftypes.WorkflowExecution{ID: "run-1", NodeExecutions: []wftypes.NodeExecution{
		{NodeID: "t", Status: wftypes.StatusCompleted, Outputs: map[string]any{"entityId": "e1"}},
		{NodeID: "skip", Status: wftypes.StatusSkipped, SkipReason: wftypes.SkipBranchNotTaken},
		{NodeID: "ask", Status: wftypes.StatusWaiting, StartedAt: &started, Outputs: map[string]any{"waitingFor": "approval"}},
		{NodeID: "next", Status: wftypes.StatusSkipped, SkipReason: wftypes.SkipRunWaiting},
	}}
	wait := wftypes.RunWait{ExecutionID: "run-1", NodeID: "ask", ApprovalID: "apr-1",
		Result: map[string]any{"decision": "approved", "approved": true}}
	resume, err := continuation(row, wait, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ask := resume.Nodes["ask"]
	if ask.Status != wftypes.StatusCompleted || ask.Outputs["approved"] != true || ask.Outputs["approvalId"] != "apr-1" || ask.DurationMs < 3_500_000 {
		t.Fatalf("waiting step = %+v", ask)
	}
	if _, kept := resume.Nodes["next"]; kept {
		t.Fatal("a step the run had not reached must run on resume")
	}
	if _, kept := resume.Nodes["skip"]; !kept || resume.ExecutionID != "run-1" {
		t.Fatalf("resume = %+v", resume)
	}
	// A timer continues with how long it waited.
	timer := wftypes.RunWait{NodeID: "ask", ParkedAt: time.Now().Add(-2 * time.Minute)}
	resume, err = continuation(row, timer, time.Now())
	if err != nil || resume.Nodes["ask"].Outputs["elapsedMs"].(int64) < 119_000 {
		t.Fatalf("timer resume = %+v, %v", resume, err)
	}
	if _, err := continuation(row, wftypes.RunWait{NodeID: "other"}, time.Now()); err == nil {
		t.Fatal("a run that does not wait at the step cannot be resumed there")
	}
}

// A run that cannot park fails at the step that tried to.
func TestWaitingStepAndFailure(t *testing.T) {
	run := &wftypes.WorkflowExecution{Status: wftypes.StatusWaiting, NodeExecutions: []wftypes.NodeExecution{
		{NodeID: "ask", Status: wftypes.StatusWaiting, Outputs: nodes.ParkForDecision(nodes.ApprovalAsk{
			Title: "Approve", ApproverType: nodes.ApproverUser, Approver: "u-1", RequesterIDs: []string{"u-2"},
		})[nodes.RunParkOutput].(map[string]any)},
	}}
	idx, park, err := waitingStep(run)
	if err != nil || idx != 0 || park.Approval.Approver != "u-1" || park.Approval.RequesterIDs[0] != "u-2" {
		t.Fatalf("waitingStep = %d %+v %v", idx, park, err)
	}
	failWaitingStep(run, idx, errors.New("approval requests are not available on this server"))
	if run.Status != wftypes.StatusError || run.NodeExecutions[0].Status != wftypes.StatusError {
		t.Fatalf("failed park = %+v", run)
	}
	if _, _, err := waitingStep(&wftypes.WorkflowExecution{}); err == nil {
		t.Fatal("a run without a waiting step has nothing to park")
	}
}

// Whoever starts a run by hand may not decide what the run asks; nobody
// started a scheduled, webhook or event run, and a test run is its author's.
func TestAskWithStarterNamesWhoStartedARunByHand(t *testing.T) {
	ask := nodes.ApprovalAsk{Title: "Approve", ApproverType: nodes.ApproverRole, Approver: "manager"}
	run := func(mode, kind, startedBy string) *wftypes.WorkflowExecution {
		return &wftypes.WorkflowExecution{Mode: mode, Input: &wftypes.RunInput{TriggerKind: kind, StartedBy: startedBy}}
	}
	cases := []struct {
		name string
		run  *wftypes.WorkflowExecution
		ask  nodes.ApprovalAsk
		want []string
	}{
		{"manual run", run(wftypes.ExecutionModeManual, "", "u-1"), ask, []string{"u-1"}},
		{"retry of a manual run", run(wftypes.ExecutionModeRetry, "", "u-1"), ask, []string{"u-1"}},
		{"test run", run(wftypes.ExecutionModeTest, "", "u-1"), ask, nil},
		{"scheduled run", run(wftypes.ExecutionModeSchedule, wftypes.TriggerKindSchedule, ""), ask, nil},
		{"replayed webhook run", run(wftypes.ExecutionModeRetry, wftypes.TriggerKindHTTP, "u-1"), ask, nil},
		{"run without input", &wftypes.WorkflowExecution{Mode: wftypes.ExecutionModeManual}, ask, nil},
		{"starter already named", run(wftypes.ExecutionModeManual, "", "u-1"),
			nodes.ApprovalAsk{RequesterIDs: []string{"u-1"}}, []string{"u-1"}},
	}
	for _, tc := range cases {
		got := askWithStarter(tc.ask, tc.run).RequesterIDs
		if len(got) != len(tc.want) || (len(got) == 1 && got[0] != tc.want[0]) {
			t.Errorf("%s: requesters = %v, want %v", tc.name, got, tc.want)
		}
	}
	if len(ask.RequesterIDs) != 0 {
		t.Fatalf("the step's own ask was changed: %v", ask.RequesterIDs)
	}
}
