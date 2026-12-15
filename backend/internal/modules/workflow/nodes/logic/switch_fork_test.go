package logic_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

func TestSwitchForkEmptySelectorTakesDefault(t *testing.T) {
	inst, ok := nodes.Default.Create("switch-fork")
	if !ok {
		t.Fatal("switch-fork not registered")
	}
	res, err := inst.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"selector": "",
			"value":    "ord-1",
			"case_1":   "approved",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("node error: %s", res.Error)
	}
	if res.Outputs["default"] != "ord-1" {
		t.Fatalf("default = %#v", res.Outputs["default"])
	}
	if _, ok := res.Outputs["case_1"]; ok {
		t.Fatal("empty selector emitted a case")
	}
}

func executeLogicNode(t *testing.T, typeID string, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	inst, ok := nodes.Default.Create(typeID)
	if !ok {
		t.Fatalf("%s not registered", typeID)
	}
	res, err := inst.Execute(nodes.NodeContext{Inputs: inputs})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A fork must emit the taken output and nothing else: the executor reads an
// absent output key as "branch not taken".
func assertOnlyOutput(t *testing.T, res nodes.NodeResult, name string, want any) {
	t.Helper()
	if res.Error != "" {
		t.Fatalf("node error: %s", res.Error)
	}
	if len(res.Outputs) != 1 {
		t.Fatalf("outputs = %#v, want only %q", res.Outputs, name)
	}
	got, emitted := res.Outputs[name]
	if !emitted || !reflect.DeepEqual(got, want) {
		t.Fatalf("outputs = %#v, want %q = %#v", res.Outputs, name, want)
	}
}

func TestSwitchForkRouting(t *testing.T) {
	order := map[string]any{"id": "ord-1"}
	tests := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"matching case", map[string]any{"selector": "approved", "case_1": "draft", "case_2": "approved"}, "case_2"},
		{"no case matches", map[string]any{"selector": "cancelled", "case_1": "draft", "case_2": "approved"}, "default"},
		{"missing selector takes default", map[string]any{"case_1": "draft"}, "default"},
		{"null selector takes default", map[string]any{"selector": nil, "case_1": "draft"}, "default"},
		{"numeric selector against a text key", map[string]any{"selector": float64(2), "case_1": "1", "case_2": "2"}, "case_2"},
		{"text selector against a numeric key", map[string]any{"selector": "2", "case_1": float64(1), "case_2": float64(2)}, "case_2"},
		{"whole numbers compare without a fraction", map[string]any{"selector": int(404), "case_1": float64(404)}, "case_1"},
		{"boolean selector", map[string]any{"selector": true, "case_1": "false", "case_2": "true"}, "case_2"},
		{"letter case matters by default", map[string]any{"selector": "Approved", "case_1": "approved"}, "default"},
		{"letter case ignored on request", map[string]any{"selector": "Approved", "ignoreCase": true, "case_1": "approved"}, "case_1"},
		{"arabic keys", map[string]any{"selector": "معتمد", "case_1": "مسودة", "case_2": "معتمد"}, "case_2"},
		{"first match wins in numeric order", map[string]any{"selector": "x", "case_10": "x", "case_2": "x", "case_1": "y"}, "case_2"},
		{"case_10 is tried after case_9", map[string]any{"selector": "x", "case_10": "x", "case_9": "x"}, "case_9"},
		{"a non-scalar case key never matches", map[string]any{"selector": "x", "case_1": map[string]any{}, "case_2": "x"}, "case_2"},
		{"settings are not cases", map[string]any{"selector": "3", "cases": float64(3), "case_1": "1"}, "default"},
	}
	for _, typeID := range []string{"switch-fork", "logic:switch-fork"} {
		for _, tt := range tests {
			t.Run(typeID+"/"+tt.name, func(t *testing.T) {
				inputs := map[string]any{"value": order}
				for name, value := range tt.inputs {
					inputs[name] = value
				}
				assertOnlyOutput(t, executeLogicNode(t, typeID, inputs), tt.want, order)
			})
		}
	}
}

func TestSwitchForkRejectsBadInputs(t *testing.T) {
	tests := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"object selector", map[string]any{"selector": map[string]any{"a": 1}, "value": "v"}, "Selector must be text, a number or a boolean."},
		{"array selector", map[string]any{"selector": []any{"a"}, "value": "v"}, "Selector must be text, a number or a boolean."},
		{"missing value", map[string]any{"selector": "a"}, "Value input is required."},
		{"bad ignoreCase", map[string]any{"selector": "a", "value": "v", "ignoreCase": "sometimes"}, "ignoreCase must be true or false."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := executeLogicNode(t, "switch-fork", tt.inputs)
			if res.Error != tt.want {
				t.Fatalf("error = %q, want %q", res.Error, tt.want)
			}
			if len(res.Outputs) != 0 {
				t.Fatalf("a failed fork must not emit a branch: %#v", res.Outputs)
			}
		})
	}
}

func TestSwitchJoin(t *testing.T) {
	tests := []struct {
		name      string
		inputs    map[string]any
		want      any
		wantError string
	}{
		{"case branch", map[string]any{"case_2": "from case 2", "cases": float64(3)}, "from case 2", ""},
		{"default branch", map[string]any{"default": map[string]any{"id": "ord-1"}}, map[string]any{"id": "ord-1"}, ""},
		{"false is a value", map[string]any{"case_1": false}, false, ""},
		{"null inputs are inactive branches", map[string]any{"case_1": nil, "default": nil, "case_7": float64(7)}, float64(7), ""},
		{"no branch", map[string]any{"cases": float64(2), "case_1": nil}, nil, "but none was provided"},
		{"two branches", map[string]any{"case_2": "b", "default": "d", "case_1": "a"}, nil, "multiple were provided (case_1, case_2, default)"},
	}
	for _, typeID := range []string{"switch-join", "logic:switch-join"} {
		for _, tt := range tests {
			t.Run(typeID+"/"+tt.name, func(t *testing.T) {
				res := executeLogicNode(t, typeID, tt.inputs)
				if tt.wantError != "" {
					if !strings.Contains(res.Error, tt.wantError) || len(res.Outputs) != 0 {
						t.Fatalf("error = %q outputs = %#v, want an error containing %q", res.Error, res.Outputs, tt.wantError)
					}
					return
				}
				assertOnlyOutput(t, res, "result", tt.want)
			})
		}
	}
}

func TestConditionalJoin(t *testing.T) {
	tests := []struct {
		name      string
		inputs    map[string]any
		want      any
		wantError string
	}{
		{"true branch", map[string]any{"true": "yes"}, "yes", ""},
		{"false branch", map[string]any{"false": map[string]any{"id": "ord-1"}}, map[string]any{"id": "ord-1"}, ""},
		{"a false value on the true branch", map[string]any{"true": false, "false": nil}, false, ""},
		{"zero on the false branch", map[string]any{"false": float64(0)}, float64(0), ""},
		{"neither branch", map[string]any{"true": nil}, nil, "neither 'true' nor 'false' was provided"},
		{"both branches", map[string]any{"true": "a", "false": "b"}, nil, "both 'true' and 'false' were provided"},
	}
	for _, typeID := range []string{"conditional-join", "logic:conditional-join"} {
		for _, tt := range tests {
			t.Run(typeID+"/"+tt.name, func(t *testing.T) {
				res := executeLogicNode(t, typeID, tt.inputs)
				if tt.wantError != "" {
					if !strings.Contains(res.Error, tt.wantError) || len(res.Outputs) != 0 {
						t.Fatalf("error = %q outputs = %#v, want an error containing %q", res.Error, res.Outputs, tt.wantError)
					}
					return
				}
				assertOnlyOutput(t, res, "result", tt.want)
			})
		}
	}
}

// What a fork emits, the matching join accepts: one active branch in, its
// value out.
func TestForkThenJoinCarriesTheValue(t *testing.T) {
	value := map[string]any{"id": "ord-1"}

	forked := executeLogicNode(t, "switch-fork", map[string]any{"value": value, "selector": "b", "case_1": "a", "case_2": "b"})
	joined := executeLogicNode(t, "switch-join", forked.Outputs)
	assertOnlyOutput(t, joined, "result", value)

	forked = executeLogicNode(t, "conditional-fork", map[string]any{"value": value, "condition": false})
	assertOnlyOutput(t, forked, "false", value)
	joined = executeLogicNode(t, "conditional-join", forked.Outputs)
	assertOnlyOutput(t, joined, "result", value)
}
