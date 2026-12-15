package execution

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// flakyNode fails its first failures calls, then succeeds.
type flakyNode struct {
	calls    *atomic.Int32
	failures int32
}

func (f flakyNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	if f.calls.Add(1) <= f.failures {
		return nodes.NodeResult{}, errors.New("upstream is down")
	}
	return nodes.NodeResult{Outputs: map[string]any{"ok": true}}, nil
}

func errorPathWorkflow(metadata map[string]string) *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-error-path",
		Nodes: []wftypes.Node{
			{ID: "call", Type: "flaky", Metadata: metadata},
			{ID: "next", Type: "echo"},
			{ID: "recover", Type: "echo"},
		},
		Edges: []wftypes.Edge{
			{ID: "ok", Source: "call", Target: "next"},
			{ID: "err", Source: "call", Target: "recover", SourceOutput: ErrorPort},
		},
	}
}

func TestRetriesRunAFailedStepAgainUntilItSucceeds(t *testing.T) {
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{"flaky": flakyNode{calls: calls, failures: 2}, "echo": echoNode{}})
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(),
		errorPathWorkflow(map[string]string{"retries": "2", "retryWaitMs": "1"}))
	if exec.Status != wftypes.StatusCompleted || byID["call"].Attempt != 3 || calls.Load() != 3 {
		t.Fatalf("status=%s attempt=%d calls=%d", exec.Status, byID["call"].Attempt, calls.Load())
	}
	if byID["next"].Status != wftypes.StatusCompleted || byID["recover"].Status != wftypes.StatusSkipped {
		t.Fatalf("success took next=%s recover=%s", byID["next"].Status, byID["recover"].Status)
	}
}

func TestErrorPathContinuesTheRunOnTheErrorExit(t *testing.T) {
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{"flaky": flakyNode{calls: calls, failures: 10}, "echo": echoNode{}})
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(),
		errorPathWorkflow(map[string]string{"retries": "1", "retryWaitMs": "1", "onError": "errorPath"}))
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("a failure on the error path failed the run: %s %q", exec.Status, exec.Error)
	}
	if byID["call"].Status != wftypes.StatusError || byID["call"].Attempt != 2 {
		t.Fatalf("the failed step is not recorded as failed: %+v", byID["call"])
	}
	if byID["recover"].Status != wftypes.StatusCompleted || byID["next"].Status != wftypes.StatusSkipped {
		t.Fatalf("error path not taken: next=%s recover=%s", byID["next"].Status, byID["recover"].Status)
	}
}

func TestWithoutErrorPathAFailureStillFailsTheRun(t *testing.T) {
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{"flaky": flakyNode{calls: calls, failures: 10}, "echo": echoNode{}})
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), errorPathWorkflow(nil))
	if exec.Status != wftypes.StatusError || calls.Load() != 1 || byID["recover"].Status != wftypes.StatusSkipped {
		t.Fatalf("status=%s calls=%d recover=%s", exec.Status, calls.Load(), byID["recover"].Status)
	}
}

func TestRetryWaitDoublesUpToTheCap(t *testing.T) {
	s := NodeSettings{}
	if s.retryWait(1) != time.Second || s.retryWait(2) != 2*time.Second || s.retryWait(9) != maxRetryBackoffWait {
		t.Fatalf("waits = %v %v %v", s.retryWait(1), s.retryWait(2), s.retryWait(9))
	}
	for _, metadata := range []map[string]string{{"retries": "6"}, {"retries": "x"}, {"retryWaitMs": "-1"}, {"onError": "ignore"}} {
		if _, err := ParseNodeSettings(metadata, wftypes.DefaultRunPolicy()); err == nil {
			t.Fatalf("metadata %v must be refused", metadata)
		}
	}
}
