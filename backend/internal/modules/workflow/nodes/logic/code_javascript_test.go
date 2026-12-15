package logic_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

func TestCodeJSNodeExecute(t *testing.T) {
	inst, ok := nodes.Default.Create("logic:core.code_js")
	if !ok {
		t.Fatal("logic:core.code_js not registered")
	}
	res, err := inst.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"code":  "$output = { value: $input.x * 2 }",
			"input": map[string]any{"x": 3},
		},
		Ctx: context.Background(),
		Env: nodes.Env{JS: scripting.NewJSExecutor()},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("node error: %s", res.Error)
	}
	result, ok := res.Outputs["result"].(map[string]any)
	if !ok {
		t.Fatalf("got %#v", res.Outputs["result"])
	}
	v := result["value"]
	if v != int64(6) && v != float64(6) {
		t.Fatalf("expected 6, got %v", v)
	}
}

func TestCodeJSNodeEmptyInputUsesEventPayload(t *testing.T) {
	inst, ok := nodes.Default.Create("logic:core.code_js")
	if !ok {
		t.Fatal("logic:core.code_js not registered")
	}
	res, err := inst.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"code":  "$output = { id: $input.id, status: $input.status }",
			"input": map[string]any{},
		},
		Ctx: context.Background(),
		Env: nodes.Env{
			JS: scripting.NewJSExecutor(),
			ERPTrigger: &nodes.ERPTriggerData{
				Payload: map[string]any{"id": "ord-1", "status": "approved"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("node error: %s", res.Error)
	}
	result, ok := res.Outputs["result"].(map[string]any)
	if !ok {
		t.Fatalf("got %#v", res.Outputs["result"])
	}
	if result["id"] != "ord-1" || result["status"] != "approved" {
		t.Fatalf("result: %#v", result)
	}
}

func TestCodeJSNodeReturnUsesRecordInput(t *testing.T) {
	inst, ok := nodes.Default.Create("logic:core.code_js")
	if !ok {
		t.Fatal("logic:core.code_js not registered")
	}
	res, err := inst.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"code":  "return input.amount * 2;",
			"input": map[string]any{},
		},
		Ctx: context.Background(),
		Env: nodes.Env{
			JS: scripting.NewJSExecutor(),
			ERPTrigger: &nodes.ERPTriggerData{
				Payload: map[string]any{"amount": 21.0},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("node error: %s", res.Error)
	}
	v := res.Outputs["result"]
	if v != int64(42) && v != float64(42) {
		t.Fatalf("expected 42, got %#v", v)
	}
}

func TestCodeJSNodeWithoutExecutorRefuses(t *testing.T) {
	inst, _ := nodes.Default.Create("logic:core.code_js")
	res, err := inst.Execute(nodes.NodeContext{
		Inputs: map[string]any{"code": "$output = { value: 1 }"},
		Ctx:    context.Background(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error == "" {
		t.Fatal("expected an error without a code executor")
	}
}

// A script that throws or runs out of time must fail the step. Reporting the
// failure only in the "error" output left the node "completed", skipped every
// step wired to "result" and let the run finish as completed.
func TestCodeJSNodeScriptFailureFailsTheNode(t *testing.T) {
	tests := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"thrown error", map[string]any{"code": `throw new Error("boom")`}, "boom"},
		{"reference error", map[string]any{"code": `$output = missingVariable.value`}, "missingVariable"},
		{"timeout", map[string]any{"code": `while (true) {}`, "timeout": 20}, "Script failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inst, _ := nodes.Default.Create("logic:core.code_js")
			res, err := inst.Execute(nodes.NodeContext{
				Inputs: tt.inputs,
				Ctx:    context.Background(),
				Env:    nodes.Env{JS: scripting.NewJSExecutor()},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(res.Error, "Script failed") || !strings.Contains(res.Error, tt.want) {
				t.Fatalf("node error = %q, want a script failure mentioning %q", res.Error, tt.want)
			}
			if _, emitted := res.Outputs["result"]; emitted {
				t.Fatalf("a failed script must not emit a result: %#v", res.Outputs)
			}
			if message, _ := res.Outputs["error"].(string); message == "" {
				t.Fatalf("the error output should carry the message for a continueOnError step: %#v", res.Outputs)
			}
		})
	}
}

func TestCodeJSNodeRejectsAnInvalidTimeout(t *testing.T) {
	for _, timeout := range []any{0, -5, 1.5, 60_001, "soon", 1e300} {
		inst, _ := nodes.Default.Create("logic:core.code_js")
		res, err := inst.Execute(nodes.NodeContext{
			Inputs: map[string]any{"code": "$output = 1", "timeout": timeout},
			Ctx:    context.Background(),
			Env:    nodes.Env{JS: scripting.NewJSExecutor()},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.Error, "Invalid timeout") {
			t.Fatalf("timeout %v: error = %q", timeout, res.Error)
		}
	}
}
