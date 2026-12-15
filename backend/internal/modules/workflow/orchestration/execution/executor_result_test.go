package execution

import (
	"math"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestMissingRequiredNodeInput(t *testing.T) {
	defs := []nodes.Parameter{{Name: "amount", Required: true}, {Name: "note"}, {Name: "item", Required: true}}
	configured := inputBindings{parameters: map[string]any{"amount": 1, "item": map[string]any{}}}
	if name, missing := missingRequiredNodeInput(configured, false, defs); missing {
		t.Fatalf("configured inputs reported %q as missing", name)
	}
	delivered := inputBindings{bound: map[string]any{"amount": 1}}
	if name, missing := missingRequiredNodeInput(delivered, false, defs); !missing || name != "item" {
		t.Fatalf("missing = %q %v, want item", name, missing)
	}
	if name, missing := missingRequiredNodeInput(delivered, true, defs); missing {
		t.Fatalf("a per-item node supplies item itself, got %q missing", name)
	}
	if name, missing := missingRequiredNodeInput(inputBindings{}, false, defs); !missing || name != "amount" {
		t.Fatalf("missing = %q %v, want amount", name, missing)
	}
}

func TestPartialNodeOutputs(t *testing.T) {
	partial, ok := partialNodeOutputs(map[string]any{"items": []any{"line"}})
	if !ok || partial["items"] == nil {
		t.Fatal("expected partial outputs")
	}
	if _, ok := partialNodeOutputs(map[string]any{"items": []any{}}); ok {
		t.Fatal("empty items should not be kept")
	}
	if _, ok := partialNodeOutputs(nil); ok {
		t.Fatal("no outputs, nothing to keep")
	}
}

func TestLastNodeExecutionError(t *testing.T) {
	got := lastNodeExecutionError([]wftypes.NodeExecution{{Error: "skip"}, {Status: wftypes.StatusError, Error: "last"}, {Status: wftypes.StatusSkipped}})
	if got != "last" {
		t.Fatalf("got %q", got)
	}
}

func TestInvalidOutput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outputs map[string]any
		path    string
	}{
		{"plain values", map[string]any{"a": 1.5, "b": "x", "c": nil, "d": []any{1, map[string]any{"e": true}}}, ""},
		{"typed containers", map[string]any{"rows": []map[string]any{{"n": 1}}, "tags": []string{"a"}, "h": map[string]string{"k": "v"}}, ""},
		{"NaN", map[string]any{"ratio": math.NaN()}, "ratio"},
		{"infinity in an object", map[string]any{"result": map[string]any{"rate": math.Inf(1)}}, "result.rate"},
		{"NaN in a list", map[string]any{"items": []any{map[string]any{"price": 1.0}, map[string]any{"price": math.NaN()}}}, "items[1].price"},
		{"NaN in typed rows", map[string]any{"rows": []map[string]any{{"n": math.NaN()}}}, "rows[0].n"},
		{"a func", map[string]any{"helper": func() {}}, "helper"},
		{"a channel in a struct", map[string]any{"v": struct{ C chan int }{}}, "v"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failure := invalidOutput(tc.outputs)
			if tc.path == "" {
				if failure != nil {
					t.Fatalf("unexpected failure: %v", failure)
				}
				return
			}
			if failure == nil {
				t.Fatal("expected a failure")
			}
			if failure.code != wftypes.NodeErrInvalidOutput || failure.params["output"] != tc.path {
				t.Fatalf("failure = %+v, want path %q", failure, tc.path)
			}
			if !strings.Contains(failure.message, `"`+tc.path+`"`) {
				t.Fatalf("message %q does not name the output", failure.message)
			}
		})
	}
}
