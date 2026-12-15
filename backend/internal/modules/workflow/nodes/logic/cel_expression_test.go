package logic_test

import (
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicnodes "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

func TestCELExpressionNode_Evaluates(t *testing.T) {
	res, err := logicnodes.CELExpressionNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"input":      map[string]any{"quantity": 5.0, "base": 10.0},
			"expression": "input.quantity * input.base",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Outputs["output"] != 50.0 {
		t.Fatalf("expected 50, got %v", res.Outputs["output"])
	}
}

func TestCELExpressionNode_BareFieldUsesTriggerPayload(t *testing.T) {
	res, err := logicnodes.CELExpressionNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"expression": "amount * 0.1",
			"input":      map[string]any{},
		},
		Env: nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
			Payload: map[string]any{"amount": 50.0},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	got, ok := res.Outputs["output"].(float64)
	if !ok || math.Abs(got-5) > 1e-9 {
		t.Fatalf("expected 5, got %v (%T)", res.Outputs["output"], res.Outputs["output"])
	}
}

func TestCELExpressionNode_MixedNumericLiteral(t *testing.T) {
	res, err := logicnodes.CELExpressionNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"expression": "amount + 1",
			"input":      map[string]any{"amount": 50.0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	got, ok := res.Outputs["output"].(float64)
	if !ok || math.Abs(got-51) > 1e-9 {
		t.Fatalf("expected 51, got %v (%T)", res.Outputs["output"], res.Outputs["output"])
	}
}

// An input that is set but is not an object (JSON text a quoted value broke)
// must fail the step. Swapping it for the event payload would evaluate the
// expression on another record.
func TestCELExpressionNode_RefusesAnInputThatIsNotAnObject(t *testing.T) {
	res, err := logicnodes.CELExpressionNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{"expression": "amount > 10", "input": `{"amount": 5, "note": "5" pipe"}`},
		Env:    nodes.Env{ERPTrigger: &nodes.ERPTriggerData{Payload: map[string]any{"amount": 50.0}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "input must be a JSON object" {
		t.Fatalf("error = %q, outputs %#v; want the input refused", res.Error, res.Outputs)
	}
}
