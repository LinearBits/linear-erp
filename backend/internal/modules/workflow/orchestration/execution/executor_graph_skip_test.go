package execution

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestShouldSkipRunsTargetsOfPlainConnections(t *testing.T) {
	action := wftypes.Node{ID: "action"}
	edges := []wftypes.Edge{{Source: "trigger", Target: "action"}}
	outputs := map[string]map[string]any{"trigger": {"timestamp": "2026-10-04T00:00:00Z"}}

	if ShouldSkip(action, edges, outputs, map[string]bool{}, map[string]bool{}) {
		t.Fatal("a plain connection from a completed step must run its target")
	}
	if !ShouldSkip(action, edges, outputs, map[string]bool{}, map[string]bool{"trigger": true}) {
		t.Fatal("a skipped source must still skip its target")
	}
	if !ShouldSkip(action, edges, outputs, map[string]bool{"trigger": true}, map[string]bool{}) {
		t.Fatal("a failed source must still skip its target")
	}
}

func TestShouldSkipRoutesNamedBranchPorts(t *testing.T) {
	yes := wftypes.Node{ID: "yes"}
	no := wftypes.Node{ID: "no"}
	edges := []wftypes.Edge{
		{Source: "cond", Target: "yes", SourceOutput: "true"},
		{Source: "cond", Target: "no", SourceOutput: "false"},
	}
	// The condition emitted only its "true" branch.
	outputs := map[string]map[string]any{"cond": {"true": map[string]any{}}}

	if ShouldSkip(yes, edges, outputs, map[string]bool{}, map[string]bool{}) {
		t.Fatal("the taken branch must run")
	}
	if !ShouldSkip(no, edges, outputs, map[string]bool{}, map[string]bool{}) {
		t.Fatal("the branch that was not taken must be skipped")
	}
}

func TestShouldSkipContinueOnErrorDoesNotRunUntakenBranch(t *testing.T) {
	node := wftypes.Node{ID: "no", Metadata: map[string]string{"continueOnError": "true"}}
	edges := []wftypes.Edge{{Source: "cond", Target: "no", SourceOutput: "false"}}
	outputs := map[string]map[string]any{"cond": {"true": map[string]any{}}}
	if !ShouldSkip(node, edges, outputs, nil, nil) {
		t.Fatal("an untaken branch must stay skipped with continueOnError")
	}
	if !ShouldSkip(node, edges, nil, nil, map[string]bool{"cond": true}) {
		t.Fatal("a skipped source cannot select a named branch")
	}
	plainEdges := []wftypes.Edge{{Source: "cond", Target: "no"}}
	if !ShouldSkip(node, plainEdges, nil, nil, map[string]bool{"cond": true}) {
		t.Fatal("continueOnError should not run after a skipped source")
	}
	if ShouldSkip(node, plainEdges, nil, map[string]bool{"cond": true}, nil) {
		t.Fatal("continueOnError should still run after a plain upstream failure")
	}
}

func TestResolveInputsRejectsCompetingActiveEdges(t *testing.T) {
	node := wftypes.Node{ID: "join"}
	edges := []wftypes.Edge{
		{Source: "a", SourceOutput: "out", Target: "join", TargetInput: "value"},
		{Source: "b", SourceOutput: "out", Target: "join", TargetInput: "value"},
		{Source: "trigger", Target: "join"},
	}
	outputs := map[string]map[string]any{
		"a":       {"out": "first"},
		"b":       {"out": "second"},
		"trigger": {"": "control"},
	}
	if _, _, err := ResolveInputs(node, edges, outputs, nil, nil, wftypes.RunIdentity{}); err == nil {
		t.Fatal("two active sources for one input must not silently overwrite")
	}
	delete(outputs, "b")
	inputs, _, err := ResolveInputs(node, edges, outputs, nil, nil, wftypes.RunIdentity{})
	if err != nil {
		t.Fatal(err)
	}
	if inputs["value"] != "first" {
		t.Fatalf("single active branch should provide its value, got %v", inputs["value"])
	}
	if _, exists := inputs[""]; exists {
		t.Fatal("a control edge must not create an unnamed input")
	}
}

func TestResolveInputsResolvesEnvTemplates(t *testing.T) {
	node := wftypes.Node{
		ID: "call",
		Inputs: []wftypes.Parameter{{
			Name:  "url",
			Value: "https://example.com/{{env.region}}",
		}},
	}
	inputs, _, err := ResolveInputs(node, nil, nil, nil, nodes.Env{Parameters: map[string]any{"region": "us"}}, wftypes.RunIdentity{})
	if err != nil {
		t.Fatal(err)
	}
	if inputs["url"] != "https://example.com/us" {
		t.Fatalf("env template: %#v", inputs["url"])
	}
}

// A node the durable process runner resolves reads the same run identity as a
// node of an automation run. Every advertised key exists even when the caller
// knows nothing about the run, so a template on workflow.* or execution.*
// never fails with "no such key".
func TestResolveInputsBindsTheRunIdentity(t *testing.T) {
	node := wftypes.Node{ID: "n", Inputs: []wftypes.Parameter{
		{Name: "label", Value: "{{ workflow.name }} / {{ workflow.id }} / {{ execution.id }} / {{ execution.mode }}"},
		{Name: "active", Value: "{{ workflow.active }}"},
	}}
	run := wftypes.RunIdentity{WorkflowID: "wf-7", WorkflowName: "approval.route", WorkflowActive: true, ExecutionID: "run-42"}
	inputs, _, err := ResolveInputs(node, nil, nil, nil, nil, run)
	if err != nil {
		t.Fatal(err)
	}
	if inputs["label"] != "approval.route / wf-7 / run-42 / " || inputs["active"] != true {
		t.Fatalf("inputs = %#v", inputs)
	}

	unknown, _, err := ResolveInputs(node, nil, nil, nil, nil, wftypes.RunIdentity{})
	if err != nil {
		t.Fatalf("an unknown run must leave the keys empty, not missing: %v", err)
	}
	if unknown["label"] != " /  /  / " || unknown["active"] != false {
		t.Fatalf("inputs = %#v", unknown)
	}
}

func TestResolveInputsPreservesValuesFromEdges(t *testing.T) {
	node := wftypes.Node{ID: "target", Inputs: []wftypes.Parameter{{Name: "in", Value: "fallback"}}}
	edges := []wftypes.Edge{{Source: "source", SourceOutput: "message", Target: "target", TargetInput: "in"}}
	outputs := map[string]map[string]any{"source": {
		"message": "{{ json.secret }}", "secret": "private",
	}}
	inputs, _, err := ResolveInputs(node, edges, outputs, nil, nil, wftypes.RunIdentity{})
	if err != nil {
		t.Fatal(err)
	}
	if inputs["in"] != "{{ json.secret }}" {
		t.Fatalf("edge data was evaluated as a template: %#v", inputs["in"])
	}
}

func TestResolveInputsUsesProvidedOutputOrder(t *testing.T) {
	node := wftypes.Node{ID: "target", Inputs: []wftypes.Parameter{{Name: "in", Value: "{{ json.status }}"}}}
	outputs := map[string]map[string]any{
		"a": {"status": "first"},
		"z": {"status": "second"},
	}
	inputs, _, err := ResolveInputs(node, nil, outputs, []string{"a", "z"}, nil, wftypes.RunIdentity{})
	if err != nil {
		t.Fatal(err)
	}
	if inputs["in"] != "second" {
		t.Fatalf("latest output was not used: %#v", inputs["in"])
	}
}

func TestExecutorRecordsInputConflict(t *testing.T) {
	registry := nodes.NewRegistry()
	registry.MustRegister(nodes.NodeType{ID: "down", Type: "down"}, func() nodes.ExecutableNode { return downstreamNode{} })
	wf := &wftypes.Workflow{
		ID: "wf-input-conflict",
		Nodes: []wftypes.Node{
			{ID: "a", Type: "down"},
			{ID: "b", Type: "down"},
			{ID: "join", Type: "down"},
		},
		Edges: []wftypes.Edge{
			{Source: "a", SourceOutput: "ran", Target: "join", TargetInput: "value"},
			{Source: "b", SourceOutput: "ran", Target: "join", TargetInput: "value"},
		},
	}
	exec, err := NewExecutor(registry, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatal(err)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("expected failed execution, got %s", exec.Status)
	}
	for _, node := range exec.NodeExecutions {
		if node.NodeID == "join" {
			if node.Status != wftypes.StatusError || node.Error == "" {
				t.Fatalf("expected a recorded input conflict, got %+v", node)
			}
			return
		}
	}
	t.Fatal("join node was not recorded")
}
