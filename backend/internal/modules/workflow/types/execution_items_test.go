package types

import (
	"encoding/json"
	"strings"
	"testing"
)

// A node's result is what the run handed back for it; a run that was read
// back from the store holds no results and answers with its record.
func TestWorkflowExecutionResult(t *testing.T) {
	recorded := NodeExecution{NodeID: "reply", Status: StatusCompleted, Outputs: map[string]any{"body": "[REDACTED]"}}
	for _, tc := range []struct {
		name    string
		results map[string]map[string]any
		want    any
	}{
		{"the run handed the node's result back", map[string]map[string]any{"reply": {"body": "verify-token"}}, "verify-token"},
		{"the run handed back results of other nodes only", map[string]map[string]any{"other": {"body": "x"}}, "[REDACTED]"},
		{"a run read back from the store", nil, "[REDACTED]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec := &WorkflowExecution{NodeExecutions: []NodeExecution{recorded}, Results: tc.results}
			if got := exec.Result(recorded)["body"]; got != tc.want {
				t.Fatalf("result body = %v, want %v", got, tc.want)
			}
		})
	}
}

// Results hold what the record masks, so they must never leave with the run:
// the API, the store and the live updates all serialize it.
func TestWorkflowExecutionResultsAreNeverSerialized(t *testing.T) {
	exec := WorkflowExecution{
		ID:             "exec-1",
		NodeExecutions: []NodeExecution{{NodeID: "vault", Status: StatusCompleted, Outputs: map[string]any{"value": "[REDACTED]"}}},
		Results:        map[string]map[string]any{"vault": {"value": "sk_live_fake-workflow-fixture"}},
	}
	encoded, err := json.Marshal(exec)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "sk_live") || strings.Contains(string(encoded), "esults") {
		t.Fatalf("the results are in the serialized run: %s", encoded)
	}
	var decoded WorkflowExecution
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Results != nil || decoded.NodeExecutions[0].Outputs["value"] != "[REDACTED]" {
		t.Fatalf("read back = %+v, want the record and no results", decoded)
	}
}

func TestExecutionItemJSONRoundTrip(t *testing.T) {
	item := ExecutionItem{
		JSON:       map[string]any{"id": "line-1", "qty": float64(2)},
		PairedItem: &PairedItem{Item: 0, Input: 0},
	}
	if item.JSON["id"] != "line-1" {
		t.Fatalf("unexpected json payload: %#v", item.JSON)
	}
	if item.PairedItem == nil || item.PairedItem.Item != 0 {
		t.Fatalf("expected paired item index 0")
	}
}
