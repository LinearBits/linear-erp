package logic_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicnodes "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

type stubValidator struct {
	inputErr  error
	outputErr error
}

func (s stubValidator) ValidateLogicInput(string, map[string]any) error  { return s.inputErr }
func (s stubValidator) ValidateLogicOutput(string, map[string]any) error { return s.outputErr }

func TestLogicInputNode_PassThrough(t *testing.T) {
	payload := map[string]any{"product_id": "p1", "quantity": 5.0}
	res, err := logicnodes.LogicInputNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{"payload": payload},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Outputs["payload"] == nil {
		t.Fatal("expected payload output")
	}
}

func TestLogicInputNode_SeedsFromRunParameters(t *testing.T) {
	// Manual/dev run: no upstream payload, parameters supplied via Env.
	params := map[string]any{"product_id": "p1", "quantity": 3.0}
	res, err := logicnodes.LogicInputNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{},
		Env:    nodes.Env{Parameters: params},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	out, ok := res.Outputs["payload"].(map[string]any)
	if !ok || out["product_id"] != "p1" {
		t.Fatalf("expected payload seeded from run parameters, got %v", res.Outputs["payload"])
	}
}

func TestLogicInputNode_ErrorsWithoutPayloadOrParameters(t *testing.T) {
	res, err := logicnodes.LogicInputNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{},
		Env:    nodes.Env{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error == "" {
		t.Fatal("expected error when neither payload input nor run parameters are present")
	}
}

func TestLogicOutputNode_ValidatesWhenWired(t *testing.T) {
	result := map[string]any{
		"product_id":   "p1",
		"final_price":  9.99,
		"price_source": "base_price",
		"line_total":   99.9,
	}
	res, err := logicnodes.LogicOutputNode{}.Execute(nodes.NodeContext{
		Inputs:   map[string]any{"result": result},
		Metadata: map[string]string{"logicKey": "pricing.resolve"},
		Env: nodes.Env{
			Logic: stubValidator{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
}
