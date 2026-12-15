package logic

import (
	"context"
	"reflect"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A step reads the same values whether the run went straight through or was
// resumed from its checkpoint: plain JSON, whatever Go types the step before
// it built its result from. Without that a step that worked after a resume
// (the checkpoint is JSON) failed in the run that never paused.
func TestAdvanceLogicProcessRun_StepsReadPlainJSONFromTheStepBefore(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("typed", testTypedNode, nil),
			testNode("ids", testRecordNode, nil),
			testNode("count", testRecordNode, nil),
			testNode("out", "logic-output", map[string]any{"result": map[string]any{"done": true}}),
		},
		Edges: []wftypes.Edge{
			edge("typed", "ids", "ids", "context"), edge("typed", "count", "count", "context"),
			edge("ids", "", "out", ""), edge("count", "", "out", ""),
		},
	}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)
	ctx, log := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil || run.Status != logicProcessStatusCompleted {
		t.Fatalf("run: status=%v err=%v", run, err)
	}
	if got, want := log.inputsOf("ids")["context"], []any{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the next step read %#v, want %#v as it would after a resume", got, want)
	}
	if got := log.inputsOf("count")["context"]; got != float64(3) {
		t.Fatalf("the next step read %#v, want the number 3 as it would after a resume", got)
	}
}

// A value JSON has no form for cannot be stored with the run. The step that
// produced it fails and names the output; stored, it made the checkpoint
// unwritable, so the run stayed "running", was reclaimed, ran its steps again
// and was finally abandoned without a word about the value.
func TestAdvanceLogicProcessRun_UnstorableOutputFailsTheStep(t *testing.T) {
	repo := newProcessRepoFake()
	graph := singleNodeGraph(testNaNNode)
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, `output "ratio"`) {
		t.Fatalf("the step must fail and name its output: status=%q error=%q", run.Status, run.Error)
	}
	stored := repo.runs["run-1"]
	if stored.Status != logicProcessStatusFailed || len(stored.NodeOutputs) != 0 || len(repo.executions) != 1 {
		t.Fatalf("the failure must be stored once and the value never: status=%s outputs=%v executions=%d",
			stored.Status, stored.NodeOutputs, len(repo.executions))
	}
	if step := traceSteps(t, run)[0]; step["status"] != processStepError {
		t.Fatalf("trace step = %v", step)
	}
}

// A template that reads a field that is not there resolves to blank. The
// trace says so on the step, with the fields of a run record's warning, so a
// process run that took an unexpected turn can be explained.
func TestAdvanceLogicProcessRun_TraceCarriesMissingFieldWarnings(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("order", testEmitNode, map[string]any{"emit": map[string]any{"customer": map[string]any{"name": "Noor"}}}),
			testNode("greet", testRecordNode, map[string]any{"context": "Dear {{ json.customer.nmae }}"}),
			testNode("out", "logic-output", map[string]any{"result": map[string]any{"done": true}}),
		},
		Edges: []wftypes.Edge{edge("order", "", "greet", ""), edge("greet", "", "out", "")},
	}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)
	ctx, log := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil || run.Status != logicProcessStatusCompleted {
		t.Fatalf("run: %+v err=%v", run, err)
	}
	if got := log.inputsOf("greet")["context"]; got != "Dear " {
		t.Fatalf("the missing field must resolve to blank, got %#v", got)
	}
	steps := traceSteps(t, run)
	want := []any{map[string]any{
		"code": wftypes.WarnMissingField, "input": "context", "expression": "json.customer.nmae", "path": "json.customer.nmae",
	}}
	if got := steps[1]["warnings"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("warnings of the step = %#v, want %#v", got, want)
	}
	for _, i := range []int{0, 2} {
		if _, warned := steps[i]["warnings"]; warned {
			t.Fatalf("a step without a missing field carries no warnings: %v", steps[i])
		}
	}
}
