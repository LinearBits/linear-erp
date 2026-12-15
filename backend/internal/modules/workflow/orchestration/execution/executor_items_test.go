package execution

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func emptyScope() *lazyScope {
	return newLazyScope(func() expressions.EvalContext { return expressions.BuildEvalContext(nil, nil, nil) })
}

func TestItemList(t *testing.T) {
	orders := []any{map[string]any{"id": "a"}, map[string]any{"id": "b"}}
	scope := newLazyScope(func() expressions.EvalContext {
		return expressions.BuildEvalContext(map[string]any{"orders": orders}, nil, nil)
	})
	for _, tc := range []struct {
		name   string
		inputs inputBindings
		want   []any
		code   string
	}{
		{"delivered by an edge", inputBindings{bound: map[string]any{"items": orders}}, orders, ""},
		{"configured template keeps its type", inputBindings{parameters: map[string]any{"items": "{{ json.orders }}"}}, orders, ""},
		{"configured literal", inputBindings{parameters: map[string]any{"items": []any{1.0, 2.0}}}, []any{1.0, 2.0}, ""},
		{"JSON text", inputBindings{bound: map[string]any{"items": `["x","y"]`}}, []any{"x", "y"}, ""},
		{"empty list", inputBindings{bound: map[string]any{"items": []any{}}}, []any{}, ""},
		{"an edge value wins over the configured one", inputBindings{
			parameters: map[string]any{"items": "{{ not valid"},
			bound:      map[string]any{"items": orders},
		}, orders, ""},
		{"nothing", inputBindings{}, nil, wftypes.NodeErrItemsNotAList},
		{"an object", inputBindings{bound: map[string]any{"items": map[string]any{"id": 1}}}, nil, wftypes.NodeErrItemsNotAList},
		{"text that is not a list", inputBindings{bound: map[string]any{"items": "[map[id:1]]"}}, nil, wftypes.NodeErrItemsNotAList},
		{"broken template", inputBindings{parameters: map[string]any{"items": "{{ jsno.orders }}"}}, nil, wftypes.NodeErrExpression},
		{"a list the run does not have is blank, not a list", inputBindings{parameters: map[string]any{"items": "{{ json.nope }}"}}, nil, wftypes.NodeErrItemsNotAList},
		{"too many", inputBindings{bound: map[string]any{"items": make([]any, maxItemsPerNode+1)}}, nil, wftypes.NodeErrTooManyItems},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, failure := itemList(tc.inputs, scope, nil)
			if tc.code != "" {
				if failure == nil || failure.code != tc.code {
					t.Fatalf("failure = %+v, want code %s", failure, tc.code)
				}
				return
			}
			if failure != nil {
				t.Fatalf("unexpected failure: %v", failure)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("items = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// GAP-141: lineagePairedItem must use the inputPort from node metadata when
// the "inputPort" key is set, rather than always using 0.
func TestLineagePairedItem_ConfigurableInputPort(t *testing.T) {
	pi := lineagePairedItem(0, "source", 2)
	if pi == nil {
		t.Fatal("lineagePairedItem returned nil")
	}
	if pi.Input != 2 {
		t.Fatalf("expected inputPort=2, got %d", pi.Input)
	}
}

func TestLineagePairedItem_DefaultInputPort(t *testing.T) {
	pi := lineagePairedItem(0, "source", 0)
	if pi == nil {
		t.Fatal("lineagePairedItem returned nil")
	}
	if pi.Input != 0 {
		t.Fatalf("expected default inputPort=0, got %d", pi.Input)
	}
}

// perItemWorkflow feeds a list from a source node into a per-item node.
func perItemWorkflow(items any, metadata map[string]string, inputs ...wftypes.Parameter) *wftypes.Workflow {
	meta := map[string]string{"executePerItem": "true"}
	for k, v := range metadata {
		meta[k] = v
	}
	return &wftypes.Workflow{
		ID: "wf-per-item",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "source"},
			{ID: "each", Type: "each", Metadata: meta, Inputs: inputs},
		},
		Edges: []wftypes.Edge{{Source: "source", Target: "each", SourceOutput: "items", TargetInput: "items"}},
	}
}

// The templates of a per-item node are resolved once per item, with the item
// in scope. Resolving them before the items are known turned "SKU {{ item.sku }}"
// into "SKU " for every item.
func TestPerItem_TemplatesSeeTheItem(t *testing.T) {
	items := []any{
		map[string]any{"sku": "A-1", "qty": 2.0},
		map[string]any{"sku": "B-2", "qty": 1000000.0},
	}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"items": items, "batch": "b-7"}},
		"each":   echoNode{},
	})
	wf := perItemWorkflow(items, map[string]string{"inputPort": "3"},
		input("label", "SKU {{ item.sku }} #{{ itemIndex }} of {{ json.batch }}"),
		input("qty", "{{ item.qty }}"),
		input("flat", "{{ json.sku }}"),
		input("fixed", "no template"),
	)
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	each := byID["each"]
	out, _ := each.Outputs["items"].([]any)
	if len(out) != 2 {
		t.Fatalf("items = %#v", each.Outputs)
	}
	first, second := out[0].(map[string]any), out[1].(map[string]any)
	if first["label"] != "SKU A-1 #0 of b-7" || second["label"] != "SKU B-2 #1 of b-7" {
		t.Fatalf("labels = %q, %q", first["label"], second["label"])
	}
	if first["qty"] != 2.0 || second["qty"] != 1000000.0 {
		t.Fatalf("a sole template must keep the item's number: %#v, %#v", first["qty"], second["qty"])
	}
	if first["flat"] != "A-1" || first["fixed"] != "no template" {
		t.Fatalf("first item inputs = %#v", first)
	}
	if got, ok := first["item"].(map[string]any); !ok || got["sku"] != "A-1" {
		t.Fatalf("the node must receive the element as its item input, got %#v", first["item"])
	}
	if each.Inputs["label"] != "SKU {{ item.sku }} #{{ itemIndex }} of {{ json.batch }}" {
		t.Fatalf("the record shows a per-item input as configured, got %#v", each.Inputs["label"])
	}
	if len(each.Items) != 2 || each.Items[1].PairedItem == nil || each.Items[1].PairedItem.Item != 1 || each.Items[1].PairedItem.Input != 3 {
		t.Fatalf("lineage = %+v", each.Items)
	}
}

// failOddNode fails for items whose "n" is odd and counts its executions.
type failOddNode struct{ calls *atomic.Int32 }

func (n failOddNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	n.calls.Add(1)
	item, _ := nc.Inputs["item"].(map[string]any)
	if v, _ := item["n"].(float64); int(v)%2 == 1 {
		return nodes.NodeResult{Error: fmt.Sprintf("n=%v is odd", v)}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"ok": true}}, nil
}

func numberedItems(count int) []any {
	items := make([]any, count)
	for i := range items {
		items[i] = map[string]any{"n": float64(i)}
	}
	return items
}

func TestPerItem_ErrorPolicy(t *testing.T) {
	for _, tc := range []struct {
		name        string
		onItemError string
		wantCalls   int32
		wantOK      int
		wantFailed  int
	}{
		{"continue runs every item", "", 6, 3, 3},
		{"continue is the explicit default", "continue", 6, 3, 3},
		{"stop ends at the first failing item", "stop", 2, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := numberedItems(6)
			calls := &atomic.Int32{}
			reg := testRegistry(map[string]nodes.ExecutableNode{
				"source": constNode{outputs: map[string]any{"items": items}},
				"each":   failOddNode{calls: calls},
			})
			wf := perItemWorkflow(items, map[string]string{"onItemError": tc.onItemError})
			exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
			each := byID["each"]
			if exec.Status != wftypes.StatusError || each.Status != wftypes.StatusError || each.ErrorCode != wftypes.NodeErrItemsFailed {
				t.Fatalf("status = %s / %s (%s)", exec.Status, each.Status, each.ErrorCode)
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("node ran %d times, want %d", calls.Load(), tc.wantCalls)
			}
			if ok, _ := each.Outputs["items"].([]any); len(ok) != tc.wantOK {
				t.Fatalf("successful items = %d, want %d", len(ok), tc.wantOK)
			}
			if each.ErrorParams["failed"] != tc.wantFailed || each.ErrorParams["total"] != 6 {
				t.Fatalf("error params = %#v", each.ErrorParams)
			}
			if !strings.Contains(each.Error, "item 1: n=1 is odd") {
				t.Fatalf("error = %q", each.Error)
			}
		})
	}
}

func TestPerItem_ManyFailuresAreSummarised(t *testing.T) {
	items := make([]any, 40)
	for i := range items {
		items[i] = map[string]any{"n": float64(2*i + 1)}
	}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"items": items}},
		"each":   failOddNode{calls: &atomic.Int32{}},
	})
	_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), perItemWorkflow(items, nil))
	message := byID["each"].Error
	if strings.Count(message, "item ") != maxReportedItemErrors || !strings.Contains(message, "and 35 more of 40 items failed") {
		t.Fatalf("error = %q", message)
	}
}

// An empty list means there is nothing to do. Running the node once anyway
// would send one message with every item field blank.
func TestPerItem_EmptyListRunsNothing(t *testing.T) {
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"items": []any{}}},
		"each":   failOddNode{calls: calls},
	})
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), perItemWorkflow(nil, nil))
	if exec.Status != wftypes.StatusCompleted || calls.Load() != 0 {
		t.Fatalf("status = %s, node ran %d times", exec.Status, calls.Load())
	}
	if out, ok := byID["each"].Outputs["items"].([]any); !ok || len(out) != 0 {
		t.Fatalf("outputs = %#v", byID["each"].Outputs)
	}
}

func TestPerItem_NeedsAList(t *testing.T) {
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"items": map[string]any{"not": "a list"}}},
		"each":   failOddNode{calls: calls},
	})
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), perItemWorkflow(nil, nil))
	if exec.Status != wftypes.StatusError || byID["each"].ErrorCode != wftypes.NodeErrItemsNotAList || calls.Load() != 0 {
		t.Fatalf("status = %s code=%s calls=%d", exec.Status, byID["each"].ErrorCode, calls.Load())
	}
}

// executePerItem=false, or no setting, keeps a list input a plain input.
func TestPerItem_OffByDefault(t *testing.T) {
	items := numberedItems(3)
	calls := &atomic.Int32{}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"items": items}},
		"each":   failOddNode{calls: calls},
	})
	for _, setting := range []string{"", "false"} {
		calls.Store(0)
		wf := perItemWorkflow(items, map[string]string{"executePerItem": setting})
		mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
		if calls.Load() != 1 {
			t.Fatalf("executePerItem=%q: node ran %d times, want once", setting, calls.Load())
		}
	}
}
