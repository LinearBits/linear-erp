package execution

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

// Whatever Go values a node builds its result from, the run carries plain
// JSON values: the next node receives, and the record holds, exactly what a
// stored run gives back. Before, an int64, a []string or a json.RawMessage
// reached the next node as that Go type and changed shape once the run was
// stored and read again.
func TestExecutor_OutputsAreJSONValues(t *testing.T) {
	type line struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	}
	typed := map[string]any{
		"count":  int64(3),
		"small":  int32(7),
		"ratio":  float32(0.5),
		"tags":   []string{"a", "b"},
		"rows":   []map[string]any{{"id": 1}},
		"labels": map[string]string{"k": "v"},
		"raw":    json.RawMessage(`{"ids":[1,2]}`),
		"line":   line{SKU: "A", Qty: 2},
		"when":   time.Date(2026, 10, 5, 7, 0, 0, 0, time.UTC),
		"text":   "plain",
		"none":   nil,
	}
	var got map[string]any
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"typed": constNode{outputs: typed},
		"call":  tokenNode{got: &got},
	})
	wf := &wftypes.Workflow{
		ID:    "wf-json-outputs",
		Nodes: []wftypes.Node{{ID: "source", Type: "typed"}, {ID: "next", Type: "call"}},
	}
	for name := range typed {
		wf.Edges = append(wf.Edges, wftypes.Edge{Source: "source", Target: "next", SourceOutput: name, TargetInput: name})
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s (%s)", exec.Status, exec.Error)
	}
	want := map[string]any{
		"count":  3.0,
		"small":  7.0,
		"ratio":  0.5,
		"tags":   []any{"a", "b"},
		"rows":   []any{map[string]any{"id": 1.0}},
		"labels": map[string]any{"k": "v"},
		"raw":    map[string]any{"ids": []any{1.0, 2.0}},
		"line":   map[string]any{"sku": "A", "qty": 2.0},
		"when":   "2026-10-05T07:00:00Z",
		"text":   "plain",
		"none":   nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the next node received %#v\nwant                   %#v", got, want)
	}
	record := byID["source"].Outputs
	if !reflect.DeepEqual(record, want) {
		t.Fatalf("recorded outputs = %#v", record)
	}
	var reloaded map[string]any
	if err := json.Unmarshal([]byte(mustJSON(t, record)), &reloaded); err != nil || !reflect.DeepEqual(reloaded, record) {
		t.Fatalf("a stored and reloaded record differs: %#v (%v)", reloaded, err)
	}
	// The node's own map is not rewritten in place.
	if _, untouched := typed["count"].(int64); !untouched {
		t.Fatalf("the node's result was modified: %#v", typed["count"])
	}
}

func waitWorkflow(metadata map[string]string) *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-wait",
		Nodes: []wftypes.Node{
			{ID: "t", Type: "receive-test"},
			{ID: "wait", Type: "logic-wait-signal", Metadata: metadata},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{
			{Source: "t", Target: "wait", SourceOutput: "payload", TargetInput: "context"},
			{Source: "wait", Target: "after", SourceOutput: "result", TargetInput: "result"},
		},
	}
}

func waitRegistry(t *testing.T) *nodes.Registry {
	t.Helper()
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"payload": map[string]any{"amount": 900.0, "auto_approve": false}}}
	})
	waitType, known := nodes.Default.Lookup("logic-wait-signal")
	if !known {
		t.Fatal("logic-wait-signal is not registered")
	}
	reg.MustRegister(waitType, func() nodes.ExecutableNode {
		instance, _ := nodes.Default.Create("logic-wait-signal")
		return instance
	})
	return reg
}

// Only a durable process run can pause for a signal. In a run that executes
// straight through, a wait step that asks to pause fails with a typed error
// naming the signal. Before, it was recorded as completed without a result,
// and every step after it was silently skipped as "branch not taken".
func TestExecutor_WaitStepFailsOutsideAProcessRun(t *testing.T) {
	wf := waitWorkflow(map[string]string{"signalName": "approval.decision"})
	exec, byID := mustExecute(t, NewExecutor(waitRegistry(t), nil), context.Background(), wf)

	wait := byID["wait"]
	if wait.Status != wftypes.StatusError || wait.ErrorCode != wftypes.NodeErrWaitOutsideProcess {
		t.Fatalf("wait = %s (%s) %q", wait.Status, wait.ErrorCode, wait.Error)
	}
	if !strings.Contains(wait.Error, `"approval.decision"`) || wait.ErrorParams["signalName"] != "approval.decision" {
		t.Fatalf("error = %q params = %#v", wait.Error, wait.ErrorParams)
	}
	if wait.Outputs != nil {
		t.Fatalf("a step that could not wait has no result, got %#v", wait.Outputs)
	}
	if after := byID["after"]; after.Status != wftypes.StatusSkipped || after.SkipReason != wftypes.SkipUpstreamFailed {
		t.Fatalf("after = %s (%s)", after.Status, after.SkipReason)
	}
	if exec.Status != wftypes.StatusError || exec.Error != wait.Error {
		t.Fatalf("run = %s %q", exec.Status, exec.Error)
	}
	if !exec.StoppedAtWait() {
		t.Fatal("the run failed only at the wait step")
	}
}

// A wait step that does not need to wait passes its context through, here as
// in a process run.
func TestExecutor_WaitStepThatSkipsCompletes(t *testing.T) {
	wf := waitWorkflow(map[string]string{"signalName": "approval.decision", "skipWhen": "amount < 1000"})
	exec, byID := mustExecute(t, NewExecutor(waitRegistry(t), nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted || byID["wait"].Status != wftypes.StatusCompleted {
		t.Fatalf("run = %s, wait = %s (%s)", exec.Status, byID["wait"].Status, byID["wait"].Error)
	}
	result, _ := byID["after"].Outputs["result"].(map[string]any)
	if result["amount"] != 900.0 || exec.StoppedAtWait() {
		t.Fatalf("after = %#v", byID["after"].Outputs)
	}
}

// StoppedAtWait is true only when the wait step is all that went wrong.
func TestStoppedAtWait(t *testing.T) {
	waitFailed := wftypes.NodeExecution{NodeID: "w", Status: wftypes.StatusError, ErrorCode: wftypes.NodeErrWaitOutsideProcess}
	otherFailed := wftypes.NodeExecution{NodeID: "x", Status: wftypes.StatusError, ErrorCode: wftypes.NodeErrFailed}
	skipped := wftypes.NodeExecution{NodeID: "s", Status: wftypes.StatusSkipped}
	for _, tc := range []struct {
		name string
		exec *wftypes.WorkflowExecution
		want bool
	}{
		{"no run", nil, false},
		{"completed", &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, false},
		{"failed before any node", &wftypes.WorkflowExecution{Status: wftypes.StatusError}, false},
		{"failed at the wait", &wftypes.WorkflowExecution{Status: wftypes.StatusError, NodeExecutions: []wftypes.NodeExecution{skipped, waitFailed}}, true},
		{"failed elsewhere too", &wftypes.WorkflowExecution{Status: wftypes.StatusError, NodeExecutions: []wftypes.NodeExecution{waitFailed, otherFailed}}, false},
		{"failed elsewhere", &wftypes.WorkflowExecution{Status: wftypes.StatusError, NodeExecutions: []wftypes.NodeExecution{otherFailed}}, false},
	} {
		if got := tc.exec.StoppedAtWait(); got != tc.want {
			t.Errorf("%s: StoppedAtWait = %v, want %v", tc.name, got, tc.want)
		}
	}
}
