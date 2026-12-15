package process

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// recordingRunner records what the registry hands to the wired runner.
type recordingRunner struct {
	signalled map[string]Answer
	cancelled []string
}

func (r *recordingRunner) Start(context.Context, string, map[string]any, string) (*ProcessRun, error) {
	return &ProcessRun{ID: "run-1", Status: "waiting", WaitNodeID: "wait", WaitSignalName: "approval.decision"}, nil
}

func (r *recordingRunner) Signal(_ context.Context, runID string, answer Answer) (*ProcessRun, error) {
	r.signalled[runID] = answer
	return &ProcessRun{ID: runID, Status: "pending"}, nil
}

func (r *recordingRunner) Cancel(_ context.Context, runID string) (*ProcessRun, error) {
	r.cancelled = append(r.cancelled, runID)
	return &ProcessRun{ID: runID, Status: "cancelled"}, nil
}

func TestRegistryWithoutARunnerRefusesEveryCall(t *testing.T) {
	reg := newRegistry()
	ctx := context.Background()
	if reg.Available() {
		t.Fatal("an empty registry reports a runner")
	}
	if _, err := reg.Start(ctx, "approval.route", nil, ""); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("Start: err=%v, want ErrNotRegistered", err)
	}
	if _, err := reg.Signal(ctx, "run-1", Answer{SignalName: "approval.decision"}); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("Signal: err=%v, want ErrNotRegistered", err)
	}
	if _, err := reg.Cancel(ctx, "run-1"); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("Cancel: err=%v, want ErrNotRegistered", err)
	}
}

// Other modules could only start a run: a decision recorded outside the
// workflow module had no way to reach the run waiting for it.
func TestRegistrySignalsAndCancelsThroughTheWiredRunner(t *testing.T) {
	reg := newRegistry()
	runner := &recordingRunner{signalled: map[string]Answer{}}
	reg.Register(runner)
	ctx := context.Background()

	answer := Answer{SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"}}
	run, err := reg.Signal(ctx, "run-1", answer)
	if err != nil || run.Status != "pending" {
		t.Fatalf("Signal: run=%+v err=%v", run, err)
	}
	if got := runner.signalled["run-1"]; !reflect.DeepEqual(got, answer) {
		t.Fatalf("runner received %+v, want the wait step and payload of %+v", got, answer)
	}

	run, err = reg.Cancel(ctx, "run-2")
	if err != nil || run.Status != "cancelled" || !reflect.DeepEqual(runner.cancelled, []string{"run-2"}) {
		t.Fatalf("Cancel: run=%+v err=%v cancelled=%v", run, err, runner.cancelled)
	}
}
