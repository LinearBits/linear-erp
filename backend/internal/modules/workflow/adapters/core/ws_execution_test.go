package core

import (
	"encoding/json"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func decodeUpdateFrame(t *testing.T, update ExecutionUpdate) (map[string]any, []map[string]any, int) {
	t.Helper()
	frame, err := executionUpdateFrame(update)
	if err != nil {
		t.Fatal(err)
	}
	var msg map[string]any
	if err := json.Unmarshal(frame, &msg); err != nil {
		t.Fatal(err)
	}
	entries, _ := msg["nodeExecutions"].([]any)
	nodes := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		node, _ := entry.(map[string]any)
		nodes = append(nodes, node)
	}
	return msg, nodes, len(frame)
}

// The update of a live run carries the state of each changed node: pending and
// executing nodes as they are, finished nodes with their record, warnings and
// reuse marker included.
func TestExecutionUpdateFrame_CarriesTheLiveNodeStates(t *testing.T) {
	msg, nodes, _ := decodeUpdateFrame(t, ExecutionUpdate{
		ExecutionID: "exec-1", WorkflowID: "wf-1", Status: wftypes.StatusExecuting,
		NodeExecutions: []wftypes.NodeExecution{
			{NodeID: "a", Status: wftypes.StatusCompleted, ReusedFrom: "exec-0", Outputs: map[string]any{"total": 3}},
			{NodeID: "b", Status: wftypes.StatusCompleted, Inputs: map[string]any{"to": nil}, Warnings: []wftypes.NodeWarning{
				{Code: wftypes.WarnMissingField, Input: "to", Expression: "entity.email", Path: "entity.email"},
			}},
			{NodeID: "c", Status: wftypes.StatusExecuting},
			{NodeID: "d", Status: wftypes.StatusPending},
			{NodeID: "e", Status: wftypes.StatusSkipped, SkipReason: wftypes.SkipBranchNotTaken},
		},
	})
	if msg["type"] != "execution_update" || msg["status"] != wftypes.StatusExecuting || msg["executionId"] != "exec-1" || msg["workflowId"] != "wf-1" {
		t.Fatalf("message = %v", msg)
	}
	want := []string{wftypes.StatusCompleted, wftypes.StatusCompleted, wftypes.StatusExecuting, wftypes.StatusPending, wftypes.StatusSkipped}
	for i, node := range nodes {
		if node["status"] != want[i] {
			t.Fatalf("node %d = %v, want status %s", i, node, want[i])
		}
		if _, truncated := node["truncated"]; truncated {
			t.Fatalf("a small entry was truncated: %v", node)
		}
	}
	if nodes[0]["reusedFrom"] != "exec-0" || nodes[4]["skipReason"] != wftypes.SkipBranchNotTaken {
		t.Fatalf("nodes = %v", nodes)
	}
	warnings, _ := nodes[1]["warnings"].([]any)
	warning, _ := warnings[0].(map[string]any)
	if warning["code"] != wftypes.WarnMissingField || warning["input"] != "to" || warning["expression"] != "entity.email" || warning["path"] != "entity.email" {
		t.Fatalf("warning = %v", warning)
	}
}

// A node result too large for a live update travels without its inputs,
// outputs and items and says so; the watcher reads them from the run record.
// Without the limit one node with a megabyte of output would be pushed to
// every open session, and a run of hundreds of nodes ending at once would be
// one frame of many megabytes.
func TestExecutionUpdateFrame_LeavesOutDetailThatIsTooLarge(t *testing.T) {
	big := strings.Repeat("x", wsNodeDetailLimit)
	_, nodes, _ := decodeUpdateFrame(t, ExecutionUpdate{
		ExecutionID: "exec-1", WorkflowID: "wf-1", Status: wftypes.StatusExecuting,
		NodeExecutions: []wftypes.NodeExecution{
			{NodeID: "small", Status: wftypes.StatusCompleted, Outputs: map[string]any{"total": 3}},
			{NodeID: "big", Status: wftypes.StatusError, Error: "upstream said no", ErrorCode: wftypes.NodeErrFailed, DurationMs: 12,
				Inputs: map[string]any{"body": big}, Outputs: map[string]any{"body": big}, Items: []wftypes.ExecutionItem{{JSON: map[string]any{"body": big}}}},
		},
	})
	if _, truncated := nodes[0]["truncated"]; truncated || nodes[0]["outputs"] == nil {
		t.Fatalf("small = %v", nodes[0])
	}
	bigNode := nodes[1]
	if bigNode["truncated"] != true {
		t.Fatalf("the large entry is not marked: %v", bigNode["nodeId"])
	}
	for _, field := range nodeDetailFields {
		if _, present := bigNode[field]; present {
			t.Fatalf("the large entry still carries %s", field)
		}
	}
	if bigNode["status"] != wftypes.StatusError || bigNode["error"] != "upstream said no" || bigNode["errorCode"] != wftypes.NodeErrFailed || bigNode["durationMs"] != 12.0 {
		t.Fatalf("the large entry lost its state: %v", bigNode)
	}

	// Many medium results: the message stays within its budget, the nodes
	// that did not fit are marked, and every node keeps its status.
	detail := strings.Repeat("y", wsNodeDetailLimit/2)
	many := make([]wftypes.NodeExecution, 0, 300)
	for range 300 {
		many = append(many, wftypes.NodeExecution{NodeID: "n", Status: wftypes.StatusCompleted, Outputs: map[string]any{"body": detail}})
	}
	_, nodes, size := decodeUpdateFrame(t, ExecutionUpdate{ExecutionID: "exec-1", WorkflowID: "wf-1", Status: wftypes.StatusCompleted, NodeExecutions: many})
	if size > wsUpdateDetailBudget+64<<10 {
		t.Fatalf("the message is %d bytes, over its budget of %d", size, wsUpdateDetailBudget)
	}
	whole, marked := 0, 0
	for _, node := range nodes {
		if node["status"] != wftypes.StatusCompleted {
			t.Fatalf("a node lost its status: %v", node)
		}
		if node["truncated"] == true {
			marked++
		} else if node["outputs"] != nil {
			whole++
		}
	}
	if whole == 0 || marked == 0 || whole+marked != 300 {
		t.Fatalf("whole=%d truncated=%d of 300", whole, marked)
	}

	// Nodes without detail never count against the budget and are never marked.
	pending := make([]wftypes.NodeExecution, 0, 500)
	for range 500 {
		pending = append(pending, wftypes.NodeExecution{NodeID: strings.Repeat("i", 64), Status: wftypes.StatusPending})
	}
	_, nodes, _ = decodeUpdateFrame(t, ExecutionUpdate{ExecutionID: "exec-1", WorkflowID: "wf-1", Status: wftypes.StatusExecuting,
		NodeExecutions: append(many[:20:20], pending...)})
	for _, node := range nodes[20:] {
		if _, truncated := node["truncated"]; truncated {
			t.Fatalf("a pending node is marked truncated: %v", node)
		}
	}
}
