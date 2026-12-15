package execution

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// parkFixture is t -> ask -approved-> yes, ask -rejected-> no, t -> side.
// ask parks the run until it is decided.
func parkFixture() (*nodes.Registry, *wftypes.Workflow, map[string]int) {
	calls := map[string]int{}
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return stepNode{name: "t", calls: calls}
	})
	reg.MustRegister(nodes.NodeType{ID: "ask", Type: "ask"}, func() nodes.ExecutableNode {
		calls["ask"]++
		return constNode{outputs: nodes.ParkForDecision(nodes.ApprovalAsk{Title: "Approve", ApproverType: nodes.ApproverRole, Approver: "supervisor"})}
	})
	for _, name := range []string{"yes", "no", "side"} {
		reg.MustRegister(nodes.NodeType{ID: name, Type: name}, func() nodes.ExecutableNode {
			return stepNode{name: name, calls: calls}
		})
	}
	wf := &wftypes.Workflow{
		ID: "wf-park",
		Nodes: []wftypes.Node{
			{ID: "t", Type: "receive-test"}, {ID: "ask", Type: "ask"},
			{ID: "yes", Type: "yes"}, {ID: "no", Type: "no"}, {ID: "side", Type: "side"},
		},
		Edges: []wftypes.Edge{
			{Source: "t", Target: "ask"},
			{Source: "ask", Target: "yes", SourceOutput: "approved"},
			{Source: "ask", Target: "no", SourceOutput: "rejected"},
			{Source: "t", Target: "side"},
		},
	}
	return reg, wf, calls
}

// A step that parks stops the run: it is recorded waiting with what it waits
// for, the run is waiting, and the steps it did not reach are skipped as
// waiting. Resumed as the same run with the step's decision, the run keeps
// what it did, continues on the decided port only, and runs what it had not
// reached.
func TestExecutor_ParkedRunWaitsAndContinuesOnTheDecidedPort(t *testing.T) {
	reg, wf, calls := parkFixture()
	ctx := WithRunOptions(context.Background(), RunOptions{ExecutionID: "run-1"})
	first, byID := mustExecute(t, NewExecutor(reg, nil), ctx, wf)
	if first.Status != wftypes.StatusWaiting || byID["ask"].Status != wftypes.StatusWaiting {
		t.Fatalf("first part = %s, ask = %+v", first.Status, byID["ask"])
	}
	if park, ok := nodes.DecodeRunPark(byID["ask"].Outputs); !ok || park.Approval.Approver != "supervisor" {
		t.Fatalf("waiting record does not say what it waits for: %+v", byID["ask"].Outputs)
	}
	for _, id := range []string{"yes", "no"} {
		if byID[id].SkipReason != wftypes.SkipRunWaiting {
			t.Fatalf("%s = %+v, want skipped as waiting", id, byID[id])
		}
	}

	records := map[string]wftypes.NodeExecution{}
	for _, ne := range first.NodeExecutions {
		if ne.Status == wftypes.StatusCompleted {
			records[ne.NodeID] = ne
		}
	}
	done := time.Now()
	decided := byID["ask"]
	decided.Status, decided.EndedAt = wftypes.StatusCompleted, &done
	decided.Outputs = map[string]any{"decision": "rejected", "rejected": true}
	records["ask"] = decided
	resumeCtx := WithRunOptions(context.Background(), RunOptions{
		ExecutionID: "run-1", Resume: &Resume{ExecutionID: "run-1", Nodes: records},
	})
	second, byID := mustExecute(t, NewExecutor(reg, nil), resumeCtx, wf)
	if second.Status != wftypes.StatusCompleted {
		t.Fatalf("resumed run = %s (%s)", second.Status, second.Error)
	}
	if byID["no"].Status != wftypes.StatusCompleted || byID["yes"].SkipReason != wftypes.SkipBranchNotTaken {
		t.Fatalf("decided ports: yes=%+v no=%+v", byID["yes"], byID["no"])
	}
	if calls["ask"] != 1 || calls["t"] != 1 {
		t.Fatalf("steps run again on resume: %v", calls)
	}
	if byID["t"].ReusedFrom != "" {
		t.Fatalf("a resumed run continues its own record, not one it reuses: %+v", byID["t"])
	}
}
