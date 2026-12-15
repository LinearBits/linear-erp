package execution

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type doubleNode struct{}

func (doubleNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	v, _ := nc.Inputs["value"].(float64)
	return nodes.NodeResult{Outputs: map[string]any{"value": v * 2}}, nil
}

func TestExecuteNodeInWorkflow(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "double", Type: "double"}, func() nodes.ExecutableNode { return doubleNode{} })
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{{
			ID:     "n1",
			Type:   "double",
			Inputs: []wftypes.Parameter{{Name: "value", Value: float64(5)}},
		}},
	}
	ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{NodeID: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	if ne.Status != wftypes.StatusCompleted {
		t.Fatalf("status=%s err=%s", ne.Status, ne.Error)
	}
	if ne.Outputs["value"] != float64(10) {
		t.Fatalf("got %v", ne.Outputs["value"])
	}
	if len(ne.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(ne.Items))
	}
}

func TestExecuteNodeResolvesTemplateInputsOnlyOnce(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{{
		ID: "target", Type: "pass", Inputs: []wftypes.Parameter{{Name: "in", Value: "{{ json.message }}"}},
	}}}
	upstream := map[string]map[string]any{"source": {
		"message": "{{ json.secret }}", "secret": "private",
	}}
	for _, tc := range []struct {
		name   string
		inputs map[string]any
	}{
		{name: "saved node inputs"},
		{name: "explicit inputs", inputs: map[string]any{"in": "{{ json.message }}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
				NodeID: "target", Inputs: tc.inputs, UpstreamOutputs: upstream,
			})
			if err != nil || ne.Status != wftypes.StatusCompleted {
				t.Fatalf("node execution failed: execution=%+v err=%v", ne, err)
			}
			if ne.Outputs["out"] != "{{ json.secret }}" || ne.Inputs["in"] != "{{ json.secret }}" {
				t.Fatalf("input data was evaluated again: execution=%+v", ne)
			}
		})
	}
}

func TestOutputsToExecutionItemsPerItem(t *testing.T) {
	items := buildExecutionItems(map[string]any{
		"items": []any{
			map[string]any{"id": "a", "pairedItem": map[string]any{"item": 0, "input": 0}},
			map[string]any{"id": "b", "pairedItem": map[string]any{"item": 1, "input": 0}},
		},
	}, nil)
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	if items[0].PairedItem == nil || items[0].PairedItem.Item != 0 {
		t.Fatalf("paired item lineage missing: %#v", items[0].PairedItem)
	}
	if items[0].JSON["pairedItem"] != nil {
		t.Fatal("pairedItem should be stripped from json payload")
	}
}

func TestExecutePerItemPairedLineage(t *testing.T) {
	items := []any{
		map[string]any{"value": float64(1)},
		map[string]any{"value": float64(2), "pairedItem": map[string]any{"item": 7}},
	}
	run := perItemRun{
		instance: doubleNode{},
		node:     wftypes.Node{ID: "n1", Type: "double"},
		inputs:   inputBindings{parameters: map[string]any{"items": items}},
		scope:    emptyScope(),
		secrets:  newRunSecrets(),
	}
	res, record, failure := run.execute(context.Background(), items)
	if failure != nil || res.Error != "" {
		t.Fatalf("per-item run failed: %v / %s", failure, res.Error)
	}
	execItems := record.items
	if len(execItems) != 2 {
		t.Fatalf("got %d exec items", len(execItems))
	}
	if execItems[0].PairedItem == nil || execItems[0].PairedItem.Item != 0 {
		t.Fatalf("expected paired item index 0, got %#v", execItems[0].PairedItem)
	}
	if execItems[1].PairedItem == nil || execItems[1].PairedItem.Item != 7 {
		t.Fatalf("an item that carries its own lineage keeps it, got %#v", execItems[1].PairedItem)
	}
}

func TestExecutePerItemResolvesConfigurationWithoutReevaluatingItemData(t *testing.T) {
	items := []any{
		map[string]any{"value": "first", "literal": "{{ json.secret }}"},
		map[string]any{"value": "second", "literal": "plain"},
	}
	bindings := inputBindings{
		parameters: map[string]any{"in": "{{ item.literal }}"},
		bound:      map[string]any{"items": items},
	}
	ctx := expressions.EvalContext{JSON: map[string]any{"secret": "private"}}
	run := perItemRun{
		instance: passNode{},
		node:     wftypes.Node{ID: "target"},
		inputs:   bindings,
		scope:    newLazyScope(func() expressions.EvalContext { return ctx }),
		secrets:  newRunSecrets(),
	}
	result, _, failure := run.execute(context.Background(), items)
	if failure != nil || result.Error != "" {
		t.Fatalf("per-item execution failed: result=%+v err=%v", result, failure)
	}
	rows := result.Outputs["items"].([]any)
	if rows[0].(map[string]any)["out"] != "{{ json.secret }}" || rows[1].(map[string]any)["out"] != "plain" {
		t.Fatalf("per-item expressions or item data changed: %#v", rows)
	}
}

// The node type of a single-node test comes from the request: recorded as
// written, each invented name became a histogram kept for the life of the
// process.
func TestMetricNodeTypeIsBounded(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "double", Type: "double"}, func() nodes.ExecutableNode { return doubleNode{} })
	e := NewExecutor(reg, nil)

	for nodeType, want := range map[string]string{
		"double":                         "double",
		"custom:acme-crm":                "unknown",
		"anything-a-caller-invents-1f9c": "unknown",
		"":                               "unknown",
	} {
		if got := e.metricNodeType(nodeType); got != want {
			t.Errorf("metricNodeType(%q) = %q, want %q", nodeType, got, want)
		}
	}
}
